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

// AssetFinder reads one asset.
type AssetFinder interface {
	// FindByID returns the asset with the ID, or model.ErrAssetNotFound.
	FindByID(ctx context.Context, id model.AssetID) (*model.Asset, error)
}

// PreparedGatewaySession is a gateway session that a ticket opened, and the
// SSH host it connects to. Its target holds no secret.
type PreparedGatewaySession struct {
	ID     model.GatewaySessionID
	Target model.SSHTarget
}

// GatewaySessions redeems tickets for gateways and gives them what they log
// in to a session's host with.
type GatewaySessions struct {
	units   model.UnitFactory
	assets  AssetFinder
	engines *secretengine.Engines
	clk     clock.Service
}

// NewGatewaySessions returns GatewaySessions that write in units of work from
// units, read assets from assets, fetch passwords from engines and take the
// time from clk.
func NewGatewaySessions(
	units model.UnitFactory,
	assets AssetFinder,
	engines *secretengine.Engines,
	clk clock.Service,
) *GatewaySessions {
	return &GatewaySessions{units: units, assets: assets, engines: engines, clk: clk}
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

	if !bindingsAllowAssetAccess(ctx, ticket.UserID, ticket.AssetID) {
		return PreparedGatewaySession{}, ErrAssetAccessDenied
	}

	asset, err := g.sshAsset(ctx, ticket.AssetID)
	if err != nil {
		return PreparedGatewaySession{}, err
	}

	target := *asset.SSH
	target.Secret = model.StoredSSHSecret{}

	return PreparedGatewaySession{ID: sessionID, Target: target}, nil
}

// IssueCredential returns the password that the gateway session logs in to
// its host with. observedHostKey is the key that the host presented, in the
// form of model.SSHTarget.HostKey. A session gets its credential once, and
// only before its ticket expires.
//
// It returns model.ErrGatewaySessionNotFound if no session with the ID waits
// for its credential, ErrHostKeyMismatch if observedHostKey isn't the
// asset's host key, and ErrCredentialUnsupported if the asset's user logs in
// with a private key. The credential counts as issued in each case but the
// first, so a host with the wrong key ends the session.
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

	asset, err := g.sshAsset(ctx, ticket.AssetID)
	if err != nil {
		return secret.Bytes{}, err
	}

	if !sshkey.SameHostKey(asset.SSH.HostKey, observedHostKey) {
		return secret.Bytes{}, ErrHostKeyMismatch
	}

	stored := asset.SSH.Secret
	if stored.Kind != model.SSHSecretKindPassword {
		return secret.Bytes{}, ErrCredentialUnsupported
	}

	engine, err := g.engines.ByName(stored.EngineName)
	if err != nil {
		return secret.Bytes{}, err
	}

	password, err := engine.Fetch(ctx, secretengine.Reference(stored.Reference))
	if err != nil {
		return secret.Bytes{}, fmt.Errorf("fetching the password of asset %s: %w", asset.ID, err)
	}

	return password, nil
}

func (g *GatewaySessions) sshAsset(ctx context.Context, id model.AssetID) (*model.Asset, error) {
	asset, err := g.assets.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if asset.SSH == nil {
		return nil, fmt.Errorf("asset %s isn't an SSH host", asset.ID)
	}

	return asset, nil
}
