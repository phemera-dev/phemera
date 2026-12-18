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

// PreparedSession is what a worker learns about a session's SSH host when it
// redeems the ticket. It holds nothing to log in with.
type PreparedSession struct {
	// HostAddress is the host's DNS name or IP address.
	HostAddress string
	Port        uint16
	// HostKey is the host's public key as the key type and the key in
	// base64, like "ssh-ed25519 AAAAC3...".
	HostKey string
	// UserName is the user that the worker logs in as on the host.
	UserName string
}

// TicketRedemptions redeems tickets and issues the credential of a redeemed ticket.
type TicketRedemptions struct {
	authorizer assetAccessAuthorizer
	units      model.UnitFactory
	engines    *secretengine.Engines
	clk        clock.Service
}

// NewTicketRedemptions returns a TicketRedemptions service.
func NewTicketRedemptions(
	authorizer assetAccessAuthorizer,
	units model.UnitFactory,
	engines *secretengine.Engines,
	clk clock.Service,
) *TicketRedemptions {
	return &TicketRedemptions{authorizer: authorizer, units: units, engines: engines, clk: clk}
}

// Prepare redeems an unexpired ticket once and returns the SSH host.
// Unknown, expired or redeemed tickets return model.ErrTicketNotRedeemable.
// ErrAssetAccessDenied after redemption leaves the ticket consumed.
// IssueCredential refuses a ticket whose Prepare failed.
func (r *TicketRedemptions) Prepare(ctx context.Context, ticketID model.TicketID) (PreparedSession, error) {
	var ticket model.Ticket

	unit := r.units.NewUnit()
	unit.Tickets().Redeem(ticketID, r.clk.Now(), &ticket)

	err := unit.Commit(ctx)
	if err != nil {
		return PreparedSession{}, err
	}

	asset, err := r.authorizer.authorizeAssetAccess(ctx, ticket.UserID, ticket.AssetID)
	if err != nil {
		return PreparedSession{}, err
	}

	target, err := sshTarget(asset)
	if err != nil {
		return PreparedSession{}, err
	}

	unit = r.units.NewUnit()
	unit.Tickets().MarkPrepared(ticket.ID, r.clk.Now())

	err = unit.Commit(ctx)
	if err != nil {
		return PreparedSession{}, err
	}

	return PreparedSession{
		HostAddress: target.Host,
		Port:        target.Port,
		HostKey:     target.HostKey,
		UserName:    target.UserName,
	}, nil
}

// IssueCredential claims the credential of a prepared ticket once before the
// ticket expires and returns its password after authorization and host-key
// checks. Other tickets return model.ErrTicketCredentialUnavailable.
// It reads the current asset; endpoint changes are not tracked.
// A successful claim remains consumed even if credential issuance fails.
func (r *TicketRedemptions) IssueCredential(
	ctx context.Context,
	ticketID model.TicketID,
	observedHostKey string,
) (secret.Bytes, error) {
	var ticket model.Ticket

	unit := r.units.NewUnit()
	unit.Tickets().IssueCredential(ticketID, r.clk.Now(), &ticket)

	err := unit.Commit(ctx)
	if err != nil {
		return secret.Bytes{}, err
	}

	asset, err := r.authorizer.authorizeAssetAccess(ctx, ticket.UserID, ticket.AssetID)
	if err != nil {
		return secret.Bytes{}, err
	}

	target, err := sshTarget(asset)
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

	engine, err := r.engines.ByName(stored.EngineName)
	if err != nil {
		return secret.Bytes{}, err
	}

	password, err := engine.Fetch(ctx, secretengine.Reference(stored.Reference))
	if err != nil {
		return secret.Bytes{}, fmt.Errorf("fetching the password of asset %s: %w", ticket.AssetID, err)
	}

	return password, nil
}

func sshTarget(asset *model.Asset) (model.SSHTarget, error) {
	if asset.SSH == nil {
		return model.SSHTarget{}, model.ErrAssetNotFound
	}

	return *asset.SSH, nil
}
