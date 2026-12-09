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
	// ErrHostKeyMismatch means the host that a worker reached presented
	// another key than the asset's host key.
	ErrHostKeyMismatch = errors.New("the host presented another key than the asset's host key")
	// ErrCredentialUnsupported means the asset's user logs in with a kind of
	// secret that a worker can't get yet.
	ErrCredentialUnsupported = errors.New("the asset's user logs in with a private key, which a worker can't get yet")
)

// PreparedSession identifies a prepared access session and its SSH target.
// Its target holds no secret.
type PreparedSession struct {
	ID     model.AccessSessionID
	Target model.SSHTarget
}

// AccessSessions manages the authority-side lifecycle of asset access
// sessions. Workers redeem tickets and request target credentials through it.
// Session gateways route access sessions without receiving target credentials.
type AccessSessions struct {
	units     model.UnitFactory
	engines   *secretengine.Engines
	clk       clock.Service
	authorize func(context.Context, model.UserID, model.AssetID) bool
}

// NewAccessSessions returns AccessSessions that write in units of work from
// units, fetch passwords from engines and take the time from clk.
func NewAccessSessions(
	units model.UnitFactory,
	engines *secretengine.Engines,
	clk clock.Service,
) *AccessSessions {
	return &AccessSessions{units: units, engines: engines, clk: clk, authorize: bindingsAllowAssetAccess}
}

// Prepare redeems the ticket with the ID for a new session and
// returns the session with the host of the ticket's asset. A ticket can be
// redeemed once, and only before it expires.
//
// It returns model.ErrTicketNotRedeemable for a ticket that is unknown,
// expired or redeemed, and ErrAssetAccessDenied if the user may no longer
// access the asset. If authorization is denied after redemption, the ticket
// remains consumed.
func (a *AccessSessions) Prepare(ctx context.Context, ticketID model.TicketID) (PreparedSession, error) {
	sessionID, err := model.NewAccessSessionID()
	if err != nil {
		return PreparedSession{}, err
	}

	var ticket model.Ticket

	unit := a.units.NewUnit()
	unit.Tickets().Redeem(ticketID, sessionID, a.clk.Now(), &ticket)

	err = unit.Commit(ctx)
	if err != nil {
		return PreparedSession{}, err
	}

	if !a.authorize(ctx, ticket.UserID, ticket.AssetID) {
		return PreparedSession{}, ErrAssetAccessDenied
	}

	target := ticket.PreparedTarget
	target.Secret = model.StoredSSHSecret{}

	return PreparedSession{ID: sessionID, Target: target}, nil
}

// IssueCredential returns the password that the worker logs in to the
// session's host with. observedHostKey is the key that the host presented, in the
// form of model.SSHTarget.HostKey. A session gets its credential once, and
// only before its ticket expires.
//
// It returns model.ErrAccessSessionNotFound if no session with the ID waits
// for its credential or if the prepared target is missing,
// ErrAssetAccessDenied if the user may no longer access the asset,
// ErrHostKeyMismatch if observedHostKey isn't the prepared target's host key,
// and ErrCredentialUnsupported if the prepared target uses a private key.
// Subsequent changes to the asset are not checked here.
// Once claimed, the credential request remains consumed even if
// authorization, host-key verification or credential retrieval fails.
func (a *AccessSessions) IssueCredential(
	ctx context.Context,
	sessionID model.AccessSessionID,
	observedHostKey string,
) (secret.Bytes, error) {
	var ticket model.Ticket

	unit := a.units.NewUnit()
	unit.Tickets().IssueCredential(sessionID, a.clk.Now(), &ticket)

	err := unit.Commit(ctx)
	if err != nil {
		return secret.Bytes{}, err
	}

	// Recheck the ticket owner's authorization before fetching the secret.
	// Keep the claim consumed even if the user's access was revoked.
	if !a.authorize(ctx, ticket.UserID, ticket.AssetID) {
		return secret.Bytes{}, ErrAssetAccessDenied
	}

	if !sshkey.SameHostKey(ticket.PreparedTarget.HostKey, observedHostKey) {
		return secret.Bytes{}, ErrHostKeyMismatch
	}

	stored := ticket.PreparedTarget.Secret
	if stored.Kind != model.SSHSecretKindPassword {
		return secret.Bytes{}, ErrCredentialUnsupported
	}

	engine, err := a.engines.ByName(stored.EngineName)
	if err != nil {
		return secret.Bytes{}, err
	}

	password, err := engine.Fetch(ctx, secretengine.Reference(stored.Reference))
	if err != nil {
		return secret.Bytes{}, fmt.Errorf("fetching the password of asset %s: %w", ticket.AssetID, err)
	}

	return password, nil
}
