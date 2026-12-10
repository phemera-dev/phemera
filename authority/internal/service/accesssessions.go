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
	// ErrHostKeyMismatch means the observed host key differs from the asset's key.
	ErrHostKeyMismatch = errors.New("the host presented another key than the asset's host key")
	// ErrCredentialUnsupported means the target uses an unsupported credential type.
	ErrCredentialUnsupported = errors.New("the asset's user logs in with a private key, which a worker can't get yet")
)

// AssetFinder reads an asset by ID.
type AssetFinder interface {
	// FindByID returns the asset or model.ErrAssetNotFound.
	FindByID(ctx context.Context, id model.AssetID) (*model.Asset, error)
}

// AccessSessions manages ticket redemption and credential issuance.
type AccessSessions struct {
	units     model.UnitFactory
	assets    AssetFinder
	engines   *secretengine.Engines
	clk       clock.Service
	authorize func(context.Context, model.UserID, model.AssetID) bool
}

// NewAccessSessions returns an AccessSessions service.
func NewAccessSessions(
	units model.UnitFactory,
	assets AssetFinder,
	engines *secretengine.Engines,
	clk clock.Service,
) *AccessSessions {
	return &AccessSessions{units: units, assets: assets, engines: engines, clk: clk, authorize: bindingsAllowAssetAccess}
}

// Prepare redeems an unexpired ticket once and returns the SSH target.
// Unknown, expired or redeemed tickets return model.ErrTicketNotRedeemable.
// ErrAssetAccessDenied after redemption leaves the ticket consumed.
func (a *AccessSessions) Prepare(ctx context.Context, ticketID model.TicketID) (model.SSHTarget, error) {
	var ticket model.Ticket

	unit := a.units.NewUnit()
	unit.Tickets().Redeem(ticketID, a.clk.Now(), &ticket)

	err := unit.Commit(ctx)
	if err != nil {
		return model.SSHTarget{}, err
	}

	if !a.authorize(ctx, ticket.UserID, ticket.AssetID) {
		return model.SSHTarget{}, ErrAssetAccessDenied
	}

	target, err := a.sshTarget(ctx, ticket.AssetID)
	if err != nil {
		return model.SSHTarget{}, err
	}

	target.Secret = model.StoredSSHSecret{}

	return target, nil
}

// IssueCredential claims the credential once before the ticket expires and
// returns its password after authorization and host-key checks.
// It reads the current asset; endpoint changes are not tracked.
// A successful claim remains consumed even if credential issuance fails.
func (a *AccessSessions) IssueCredential(
	ctx context.Context,
	ticketID model.TicketID,
	observedHostKey string,
) (secret.Bytes, error) {
	var ticket model.Ticket

	unit := a.units.NewUnit()
	unit.Tickets().IssueCredential(ticketID, a.clk.Now(), &ticket)

	err := unit.Commit(ctx)
	if err != nil {
		return secret.Bytes{}, err
	}

	if !a.authorize(ctx, ticket.UserID, ticket.AssetID) {
		return secret.Bytes{}, ErrAssetAccessDenied
	}

	target, err := a.sshTarget(ctx, ticket.AssetID)
	if err != nil {
		return secret.Bytes{}, err
	}

	if !sshkey.SameHostKey(target.HostKey, observedHostKey) {
		return secret.Bytes{}, ErrHostKeyMismatch
	}

	stored := target.Secret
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

func (a *AccessSessions) sshTarget(ctx context.Context, id model.AssetID) (model.SSHTarget, error) {
	asset, err := a.assets.FindByID(ctx, id)
	if err != nil {
		return model.SSHTarget{}, err
	}

	if asset.SSH == nil {
		return model.SSHTarget{}, model.ErrAssetNotFound
	}

	return *asset.SSH, nil
}
