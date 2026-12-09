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
	// ErrHostKeyMismatch means the observed host key differs from the prepared key.
	ErrHostKeyMismatch = errors.New("the host presented another key than the asset's host key")
	// ErrCredentialUnsupported means the target uses an unsupported credential type.
	ErrCredentialUnsupported = errors.New("the asset's user logs in with a private key, which a worker can't get yet")
)

// PreparedSession holds the session ID and SSH target, without credentials.
type PreparedSession struct {
	ID     model.AccessSessionID
	Target model.SSHTarget
}

// AccessSessions manages ticket redemption and credential issuance.
type AccessSessions struct {
	units     model.UnitFactory
	engines   *secretengine.Engines
	clk       clock.Service
	authorize func(context.Context, model.UserID, model.AssetID) bool
}

// NewAccessSessions returns an AccessSessions service.
func NewAccessSessions(
	units model.UnitFactory,
	engines *secretengine.Engines,
	clk clock.Service,
) *AccessSessions {
	return &AccessSessions{units: units, engines: engines, clk: clk, authorize: bindingsAllowAssetAccess}
}

// Prepare redeems an unexpired ticket once and returns the SSH target.
// Unknown, expired or redeemed tickets return model.ErrTicketNotRedeemable.
// ErrAssetAccessDenied after redemption leaves the ticket consumed.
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

// IssueCredential claims the credential once before the ticket expires and
// returns its password after authorization and host-key checks.
// It uses the prepared target without checking for asset changes.
// A successful claim remains consumed even if credential issuance fails.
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
