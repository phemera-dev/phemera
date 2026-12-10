package service

import (
	"context"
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
	finder := &fakeAssetFinder{asset: credentialClaimAsset()}
	unit := &fakeTicketUnit{result: ticket, commitErr: model.ErrTicketCredentialUnavailable}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	sessions := NewAccessSessions(unit, finder, engines, clk)
	checks := 0
	sessions.authorize = func(context.Context, model.UserID, model.AssetID) bool {
		checks++

		return true
	}

	// act
	password, err := sessions.IssueCredential(t.Context(), ticketID, finder.asset.SSH.HostKey)

	// assert
	require.ErrorIs(t, err, model.ErrTicketCredentialUnavailable)
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.claimCalled)
	assert.False(t, unit.redeemCalled)
	assert.Equal(t, ticketID, unit.ticketID)
	assert.Equal(t, now, unit.now)
	assert.Empty(t, password.Reveal())
	assert.Zero(t, checks)
	assert.Zero(t, finder.calls)
	assert.Zero(t, engine.Fetches)
}

func TestIssueCredentialFetchesTheSecretAfterCommit(t *testing.T) {
	t.Parallel()

	// arrange
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clk, _ := clock.NewMockClock(now)
	ticketID := model.TicketID{1}
	ticket := credentialClaimTicket()
	finder := &fakeAssetFinder{asset: credentialClaimAsset()}
	unit := &fakeTicketUnit{result: ticket}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	sessions := NewAccessSessions(unit, finder, engines, clk)
	checks := 0
	sessions.authorize = func(_ context.Context, userID model.UserID, assetID model.AssetID) bool {
		checks++

		assert.True(t, unit.commitCalled)
		assert.Zero(t, engine.Fetches)
		assert.Zero(t, finder.calls)
		assert.Equal(t, ticket.UserID, userID)
		assert.Equal(t, ticket.AssetID, assetID)

		return true
	}

	// act
	password, err := sessions.IssueCredential(t.Context(), ticketID, finder.asset.SSH.HostKey)

	// assert
	require.NoError(t, err)
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.claimCalled)
	assert.False(t, unit.redeemCalled)
	assert.Equal(t, ticketID, unit.ticketID)
	assert.Equal(t, now, unit.now)
	assert.Equal(t, "the password", string(password.Reveal()))
	assert.Equal(t, 1, checks)
	assert.Equal(t, 1, finder.calls)
	assert.Equal(t, ticket.AssetID, finder.id)
	assert.Equal(t, 1, engine.Fetches)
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

// fakeTicketUnit implements a unit of work for one ticket operation.
type fakeTicketUnit struct {
	result       model.Ticket
	commitErr    error
	destination  *model.Ticket
	ticketID     model.TicketID
	now          time.Time
	commitCalled bool
	redeemCalled bool
	claimCalled  bool
}

func (f *fakeTicketUnit) NewUnit() model.Unit {
	return f
}

func (f *fakeTicketUnit) Users() model.UserReadWriter {
	panic("unexpected Users call")
}

func (f *fakeTicketUnit) Sessions() model.SessionReadWriter {
	panic("unexpected Sessions call")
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

func (f *fakeTicketUnit) Commit(_ context.Context) error {
	f.commitCalled = true
	// Even a failed commit may populate the output model. The service must
	// not use it to release a credential unless Commit succeeds.
	*f.destination = f.result

	return f.commitErr
}

func TestIssueCredentialReturnsUnknownEngineError(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	finder := &fakeAssetFinder{asset: credentialClaimAsset()}
	unit := &fakeTicketUnit{result: ticket}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"another-engine": engine})
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	sessions := NewAccessSessions(unit, finder, engines, clk)

	// act
	password, err := sessions.IssueCredential(t.Context(), model.TicketID{1}, finder.asset.SSH.HostKey)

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
	finder := &fakeAssetFinder{asset: credentialClaimAsset()}
	unit := &fakeTicketUnit{result: ticket}
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	sessions := NewAccessSessions(unit, finder, engines, clk)

	// act
	password, err := sessions.IssueCredential(t.Context(), model.TicketID{1}, finder.asset.SSH.HostKey)

	// assert
	require.ErrorIs(t, err, secretengine.ErrNotFound)
	assert.Contains(t, err.Error(), ticket.AssetID.String())
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.Equal(t, 1, engine.Fetches)
}

// fakeAssetFinder records asset lookups independently of the unit of work.
type fakeAssetFinder struct {
	asset *model.Asset
	err   error
	id    model.AssetID
	calls int
}

func (f *fakeAssetFinder) FindByID(_ context.Context, id model.AssetID) (*model.Asset, error) {
	f.id = id
	f.calls++

	return f.asset, f.err
}

func TestIssueCredentialReturnsTheErrorFromFindingTheAsset(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	finder := &fakeAssetFinder{err: model.ErrAssetNotFound}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	sessions := NewAccessSessions(unit, finder, engines, clk)

	// act
	password, err := sessions.IssueCredential(t.Context(), ticket.ID, credentialClaimAsset().SSH.HostKey)

	// assert
	require.ErrorIs(t, err, model.ErrAssetNotFound)
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.Equal(t, ticket.AssetID, finder.id)
	assert.Zero(t, engine.Fetches)
}

func TestPrepareReturnsTheErrorFromFindingTheAsset(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	finder := &fakeAssetFinder{err: model.ErrAssetNotFound}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	sessions := NewAccessSessions(unit, finder, nil, clk)

	// act
	target, err := sessions.Prepare(t.Context(), ticket.ID)

	// assert
	require.ErrorIs(t, err, model.ErrAssetNotFound)
	assert.Zero(t, target)
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.redeemCalled)
	assert.False(t, unit.claimCalled)
	assert.Equal(t, ticket.AssetID, finder.id)
}

func TestIssueCredentialRejectsAnAssetWithoutAnSSHTarget(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeTicketUnit{result: ticket}
	finder := &fakeAssetFinder{asset: &model.Asset{ID: ticket.AssetID}}
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	sessions := NewAccessSessions(unit, finder, nil, clk)

	// act
	password, err := sessions.IssueCredential(t.Context(), ticket.ID, credentialClaimAsset().SSH.HostKey)

	// assert
	require.ErrorIs(t, err, model.ErrAssetNotFound)
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.True(t, unit.claimCalled)
}
