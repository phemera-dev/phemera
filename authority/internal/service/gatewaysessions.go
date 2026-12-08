package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/sshkey"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

var (
	// ErrHostKeyMismatch means the host that a gateway reached presented
	// another key than the asset's host key.
	ErrHostKeyMismatch = errors.New("the host presented another key than the asset's host key")
	// ErrCredentialUnsupported means the asset's user logs in with a kind of
	// secret that a gateway can't get yet.
	ErrCredentialUnsupported = errors.New("the asset's user logs in with a private key, which a gateway can't get yet")
)

// PreparedGatewaySession is a gateway session that a ticket opened, and the
// SSH host it connects to. Its target holds no secret.
type PreparedGatewaySession struct {
	ID     model.GatewaySessionID
	Target model.SSHTarget
}

// GatewaySessions redeems tickets for gateways and gives them what they log
// in to a session's host with.
type GatewaySessions struct {
	units     model.UnitFactory
	engines   *secretengine.Engines
	clk       clock.Service
	authorize func(context.Context, model.UserID, model.AssetID) bool
}

// NewGatewaySessions returns GatewaySessions that write in units of work from
// units, fetch passwords from engines and take the
// time from clk.
func NewGatewaySessions(
	units model.UnitFactory,
	engines *secretengine.Engines,
	clk clock.Service,
) *GatewaySessions {
	return &GatewaySessions{units: units, engines: engines, clk: clk, authorize: bindingsAllowAssetAccess}
}

// Prepare redeems the ticket with the ID for a new gateway session and
// returns the session with the host of the ticket's asset. A ticket can be
// redeemed once, and only before it expires.
//
// It returns model.ErrTicketNotRedeemable for a ticket that is unknown,
// expired or redeemed, and ErrAssetAccessDenied if the user may no longer
// access the asset. The ticket counts as redeemed in both cases.
func (g *GatewaySessions) Prepare(ctx context.Context, ticketID model.TicketID) (PreparedGatewaySession, error) {
	sessionID, err := model.NewGatewaySessionID()
	if err != nil {
		return PreparedGatewaySession{}, err
	}

	var ticket model.Ticket

	unit := g.units.NewUnit()
	unit.Tickets().Redeem(ticketID, sessionID, g.clk.Now(), &ticket)

	err = unit.Commit(ctx)
	if err != nil {
		return PreparedGatewaySession{}, err
	}

	if !g.authorize(ctx, ticket.UserID, ticket.AssetID) {
		return PreparedGatewaySession{}, ErrAssetAccessDenied
	}

	target := ticket.PreparedTarget
	target.Secret = model.StoredSSHSecret{}

	return PreparedGatewaySession{ID: sessionID, Target: target}, nil
}

// IssueCredential returns the password that the gateway session logs in to
// its host with. observedHostKey is the key that the host presented, in the
// form of model.SSHTarget.HostKey. A session gets its credential once, and
// only before its ticket expires.
//
// It returns model.ErrGatewaySessionNotFound if no session with the ID waits
// for its credential, ErrAssetAccessDenied if the user may no longer access
// the asset, ErrHostKeyMismatch if observedHostKey isn't the asset's host
// key, and ErrCredentialUnsupported if the asset's user logs in with a
// private key. Once claimed, the credential request remains consumed even
// if authorization, host-key verification or credential retrieval fails.
func (g *GatewaySessions) IssueCredential(
	ctx context.Context,
	sessionID model.GatewaySessionID,
	observedHostKey string,
) (secret.Bytes, error) {
	var ticket model.Ticket

	unit := g.units.NewUnit()
	unit.Tickets().IssueCredential(sessionID, g.clk.Now(), &ticket)

	err := unit.Commit(ctx)
	if err != nil {
		return secret.Bytes{}, err
	}

	// Recheck the ticket owner's authorization before fetching the secret.
	// Keep the claim consumed even if the user's access was revoked.
	if !g.authorize(ctx, ticket.UserID, ticket.AssetID) {
		return secret.Bytes{}, ErrAssetAccessDenied
	}

	if !sshkey.SameHostKey(ticket.PreparedTarget.HostKey, observedHostKey) {
		return secret.Bytes{}, ErrHostKeyMismatch
	}

	stored := ticket.PreparedTarget.Secret
	if stored.Kind != model.SSHSecretKindPassword {
		return secret.Bytes{}, ErrCredentialUnsupported
	}

	engine, err := g.engines.ByName(stored.EngineName)
	if err != nil {
		return secret.Bytes{}, err
	}

	password, err := engine.Fetch(ctx, secretengine.Reference(stored.Reference))
	if err != nil {
		return secret.Bytes{}, fmt.Errorf("fetching the password of asset %s: %w", ticket.AssetID, err)
	}

	return password, nil
}
