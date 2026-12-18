package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/The127/go-clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/internal/secretengine"
	"github.com/phemera-dev/phemera/internal/secretengine/enginetest"
)

func TestIssueCredentialReturnsTheErrorFromCommit(t *testing.T) {
	t.Parallel()

	// arrange
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clk, _ := clock.NewMockClock(now)
	ticketID := model.TicketID{1}
	ticket := credentialClaimTicket()
	asset := credentialClaimAsset()
	unit := &fakeTicketUnit{result: ticket, commitErr: model.ErrTicketCredentialUnavailable}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	checks := 0
	authorizer := assetAccessFunc(func(context.Context, model.UserID, model.AssetID) (*model.Asset, error) {
		checks++

		return asset, nil
	})
	ticketRedemptions := NewTicketRedemptions(authorizer, unit, engines, clk)

	// act
	password, err := ticketRedemptions.IssueCredential(t.Context(), ticketID, asset.SSH.HostKey)

	// assert
	require.ErrorIs(t, err, model.ErrTicketCredentialUnavailable)
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.claimCalled)
	assert.False(t, unit.redeemCalled)
	assert.Equal(t, ticketID, unit.ticketID)
	assert.Equal(t, now, unit.now)
	assert.Empty(t, password.Reveal())
	assert.Zero(t, checks)
	assert.Zero(t, engine.Fetches)
}

func TestIssueCredentialFetchesTheSecretAfterCommit(t *testing.T) {
	t.Parallel()

	// arrange
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clk, _ := clock.NewMockClock(now)
	ticketID := model.TicketID{1}
	ticket := credentialClaimTicket()
	asset := credentialClaimAsset()
	unit := &fakeTicketUnit{result: ticket}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	checks := 0
	authorizer := assetAccessFunc(func(_ context.Context, userID model.UserID, assetID model.AssetID) (*model.Asset, error) {
		checks++

		assert.True(t, unit.commitCalled)
		assert.Zero(t, engine.Fetches)
		assert.Equal(t, ticket.UserID, userID)
		assert.Equal(t, ticket.AssetID, assetID)

		return asset, nil
	})
	ticketRedemptions := NewTicketRedemptions(authorizer, unit, engines, clk)

	// act
	password, err := ticketRedemptions.IssueCredential(t.Context(), ticketID, asset.SSH.HostKey)

	// assert
	require.NoError(t, err)
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.claimCalled)
	assert.False(t, unit.redeemCalled)
	assert.Equal(t, ticketID, unit.ticketID)
	assert.Equal(t, now, unit.now)
	assert.Equal(t, "the password", string(password.Reveal()))
	assert.Equal(t, 1, checks)
	assert.Equal(t, 1, engine.Fetches)
}

// assetAccessFunc is a function that takes the place of an Authorizer.
type assetAccessFunc func(ctx context.Context, userID model.UserID, assetID model.AssetID) (*model.Asset, error)

func (f assetAccessFunc) authorizeAssetAccess(
	ctx context.Context,
	userID model.UserID,
	assetID model.AssetID,
) (*model.Asset, error) {
	return f(ctx, userID, assetID)
}

func allowAccessTo(asset *model.Asset) assetAccessFunc {
	return func(context.Context, model.UserID, model.AssetID) (*model.Asset, error) {
		return asset, nil
	}
}

func credentialClaimTicket() model.Ticket {
	return model.Ticket{
		ID:      model.TicketID{1},
		UserID:  model.UserID{3},
		AssetID: model.AssetID{4},
	}
}

func credentialClaimAsset() *model.Asset {
	return &model.Asset{
		ID:   model.AssetID{4},
		Kind: model.AssetKindSSH,
		SSH: &model.SSHTarget{
			Host:     "bastion.example",
			Port:     2222,
			HostKey:  "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0",
			UserName: "deploy",
			Secret: model.StoredSSHSecret{
				EngineName: "test-engine",
				Reference:  "reference-1",
				Kind:       model.SSHSecretKindPassword,
			},
		},
	}
}

// fakeTicketUnit implements the units of work of one ticket operation.
type fakeTicketUnit struct {
	result             model.Ticket
	commitErr          error
	markPreparedErr    error
	destination        *model.Ticket
	ticketID           model.TicketID
	now                time.Time
	commitCalled       bool
	redeemCalled       bool
	claimCalled        bool
	markPreparedCalled bool
	preparedTicketID   model.TicketID
	preparedAt         time.Time
	preparedCommitted  bool
}

func (f *fakeTicketUnit) NewUnit() model.Unit {
	return f
}

func (f *fakeTicketUnit) Users() model.UserReadWriter {
	panic("unexpected Users call")
}

func (f *fakeTicketUnit) LoginSessions() model.LoginSessionReadWriter {
	panic("unexpected LoginSessions call")
}

func (f *fakeTicketUnit) Projects() model.ProjectReadWriter {
	panic("unexpected Projects call")
}

func (f *fakeTicketUnit) Roles() model.RoleReadWriter {
	panic("unexpected Roles call")
}

func (f *fakeTicketUnit) Assets() model.AssetReadWriter {
	panic("unexpected Assets call")
}

func (f *fakeTicketUnit) Bindings() model.BindingReadWriter {
	panic("unexpected Bindings call")
}

func (f *fakeTicketUnit) StoredSecrets() model.StoredSecretWriter {
	panic("unexpected StoredSecrets call")
}

func (f *fakeTicketUnit) Tickets() model.TicketReadWriter {
	return f
}

func (f *fakeTicketUnit) Add(_ *model.Ticket) {
	panic("unexpected Add call")
}

func (f *fakeTicketUnit) Redeem(ticketID model.TicketID, now time.Time, ticket *model.Ticket) {
	f.redeemCalled = true
	f.ticketID = ticketID
	f.now = now
	f.destination = ticket
}

func (f *fakeTicketUnit) IssueCredential(ticketID model.TicketID, now time.Time, ticket *model.Ticket) {
	f.claimCalled = true
	f.ticketID = ticketID
	f.now = now
	f.destination = ticket
}

func (f *fakeTicketUnit) MarkPrepared(ticketID model.TicketID, now time.Time) {
	f.markPreparedCalled = true
	f.preparedTicketID = ticketID
	f.preparedAt = now
}

func (f *fakeTicketUnit) Commit(_ context.Context) error {
	f.commitCalled = true

	if f.markPreparedCalled {
		f.preparedCommitted = f.markPreparedErr == nil

		return f.markPreparedErr
	}

	// Even a failed commit may populate the output model. The service must
	// not use it to release a credential unless Commit succeeds.
	*f.destination = f.result

	return f.commitErr
}

func TestIssueCredentialReturnsUnknownEngineError(t *testing.T) {
	t.Parallel()

	// arrange
	asset := credentialClaimAsset()
	unit := &fakeTicketUnit{result: credentialClaimTicket()}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"another-engine": engine})
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	ticketRedemptions := NewTicketRedemptions(allowAccessTo(asset), unit, engines, clk)

	// act
	password, err := ticketRedemptions.IssueCredential(t.Context(), model.TicketID{1}, asset.SSH.HostKey)

	// assert
	require.ErrorIs(t, err, secretengine.ErrUnknownEngine)
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.Zero(t, engine.Fetches)
}

func TestIssueCredentialReturnsTheErrorFromFetchingThePassword(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	asset := credentialClaimAsset()
	unit := &fakeTicketUnit{result: ticket}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	ticketRedemptions := NewTicketRedemptions(allowAccessTo(asset), unit, engines, clk)

	// act
	password, err := ticketRedemptions.IssueCredential(t.Context(), model.TicketID{1}, asset.SSH.HostKey)

	// assert
	require.ErrorIs(t, err, secretengine.ErrNotFound)
	assert.Contains(t, err.Error(), ticket.AssetID.String())
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.Equal(t, 1, engine.Fetches)
}

func denyAccess(context.Context, model.UserID, model.AssetID) (*model.Asset, error) {
	return nil, ErrAssetAccessDenied
}

func TestIssueCredentialReturnsTheErrorFromTheAccessCheck(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	ticketRedemptions := NewTicketRedemptions(assetAccessFunc(denyAccess), unit, engines, clk)

	// act
	password, err := ticketRedemptions.IssueCredential(t.Context(), ticket.ID, credentialClaimAsset().SSH.HostKey)

	// assert
	require.ErrorIs(t, err, ErrAssetAccessDenied)
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.claimCalled)
	assert.Zero(t, engine.Fetches)
}

func TestPrepareReturnsTheErrorFromCommit(t *testing.T) {
	t.Parallel()

	// arrange
	commitErr := errors.New("the transaction did not commit")
	unit := &fakeTicketUnit{result: credentialClaimTicket(), commitErr: commitErr}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	checks := 0
	authorizer := assetAccessFunc(func(context.Context, model.UserID, model.AssetID) (*model.Asset, error) {
		checks++

		return credentialClaimAsset(), nil
	})
	ticketRedemptions := NewTicketRedemptions(authorizer, unit, nil, clk)

	// act
	target, err := ticketRedemptions.Prepare(t.Context(), model.TicketID{1})

	// assert
	require.ErrorIs(t, err, commitErr)
	assert.Zero(t, target)
	assert.Zero(t, checks)
}

func TestPrepareReturnsTheErrorFromTheAccessCheck(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	ticketRedemptions := NewTicketRedemptions(assetAccessFunc(denyAccess), unit, nil, clk)

	// act
	prepared, err := ticketRedemptions.Prepare(t.Context(), ticket.ID)

	// assert
	require.ErrorIs(t, err, ErrAssetAccessDenied)
	assert.Zero(t, prepared)
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.redeemCalled)
	assert.False(t, unit.claimCalled)
}

func TestPrepareAsksTheAccessCheckForTheUserAndTheAssetOfTheTicket(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	asset := credentialClaimAsset()
	unit := &fakeTicketUnit{result: ticket}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))

	var (
		checkedUserID  model.UserID
		checkedAssetID model.AssetID
	)

	authorizer := assetAccessFunc(func(_ context.Context, userID model.UserID, assetID model.AssetID) (*model.Asset, error) {
		checkedUserID, checkedAssetID = userID, assetID

		return asset, nil
	})
	ticketRedemptions := NewTicketRedemptions(authorizer, unit, nil, clk)

	// act
	prepared, err := ticketRedemptions.Prepare(t.Context(), ticket.ID)

	// assert
	require.NoError(t, err)
	assert.Equal(t, ticket.UserID, checkedUserID)
	assert.Equal(t, ticket.AssetID, checkedAssetID)
	assert.Equal(t, asset.SSH.Host, prepared.HostAddress)
}

func TestPrepareMarksTheTicketPreparedAfterTheAccessCheck(t *testing.T) {
	t.Parallel()

	// arrange
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clk, _ := clock.NewMockClock(now)
	ticket := credentialClaimTicket()
	asset := credentialClaimAsset()
	unit := &fakeTicketUnit{result: ticket}
	preparedBeforeTheCheck := false
	authorizer := assetAccessFunc(func(context.Context, model.UserID, model.AssetID) (*model.Asset, error) {
		preparedBeforeTheCheck = unit.preparedCommitted

		return asset, nil
	})
	ticketRedemptions := NewTicketRedemptions(authorizer, unit, nil, clk)

	// act
	_, err := ticketRedemptions.Prepare(t.Context(), ticket.ID)

	// assert
	require.NoError(t, err)
	assert.False(t, preparedBeforeTheCheck)
	assert.True(t, unit.preparedCommitted)
	assert.Equal(t, ticket.ID, unit.preparedTicketID)
	assert.Equal(t, now, unit.preparedAt)
}

func TestPrepareDoesNotMarkTheTicketPreparedIfAccessIsDenied(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	ticketRedemptions := NewTicketRedemptions(assetAccessFunc(denyAccess), unit, nil, clk)

	// act
	_, err := ticketRedemptions.Prepare(t.Context(), ticket.ID)

	// assert
	require.ErrorIs(t, err, ErrAssetAccessDenied)
	assert.False(t, unit.preparedCommitted)
}

func TestPrepareDoesNotMarkTheTicketPreparedIfTheAssetHasNoSSHTarget(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	ticketRedemptions := NewTicketRedemptions(allowAccessTo(&model.Asset{ID: ticket.AssetID}), unit, nil, clk)

	// act
	prepared, err := ticketRedemptions.Prepare(t.Context(), ticket.ID)

	// assert
	require.ErrorIs(t, err, model.ErrAssetNotFound)
	assert.Zero(t, prepared)
	assert.False(t, unit.preparedCommitted)
}

func TestPrepareReturnsNoTargetIfTheTicketCannotBeMarkedPrepared(t *testing.T) {
	t.Parallel()

	// arrange
	errCommit := errors.New("the database is unreachable")
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket, markPreparedErr: errCommit}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	ticketRedemptions := NewTicketRedemptions(allowAccessTo(credentialClaimAsset()), unit, nil, clk)

	// act
	prepared, err := ticketRedemptions.Prepare(t.Context(), ticket.ID)

	// assert
	require.ErrorIs(t, err, errCommit)
	assert.Zero(t, prepared)
}

func TestIssueCredentialRejectsAnAssetWithoutAnSSHTarget(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	ticketRedemptions := NewTicketRedemptions(allowAccessTo(&model.Asset{ID: ticket.AssetID}), unit, nil, clk)

	// act
	password, err := ticketRedemptions.IssueCredential(t.Context(), ticket.ID, credentialClaimAsset().SSH.HostKey)

	// assert
	require.ErrorIs(t, err, model.ErrAssetNotFound)
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.claimCalled)
}
