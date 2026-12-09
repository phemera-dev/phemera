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
)

func TestIssueCredentialReturnsTheErrorFromCommit(t *testing.T) {
	t.Parallel()

	// arrange
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clk, _ := clock.NewMockClock(now)
	sessionID := model.AccessSessionID{1}
	ticket := credentialClaimTicket()
	unit := &fakeCredentialClaim{result: ticket, commitErr: model.ErrAccessSessionNotFound}
	engine := &fakeEngine{values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	sessions := NewAccessSessions(unit, engines, clk)
	checks := 0
	sessions.authorize = func(context.Context, model.UserID, model.AssetID) bool {
		checks++

		return true
	}

	// act
	password, err := sessions.IssueCredential(t.Context(), sessionID, ticket.PreparedTarget.HostKey)

	// assert
	require.ErrorIs(t, err, model.ErrAccessSessionNotFound)
	assert.True(t, unit.commitCalled)
	assert.Equal(t, sessionID, unit.sessionID)
	assert.Equal(t, now, unit.now)
	assert.Empty(t, password.Reveal())
	assert.Zero(t, checks)
	assert.Zero(t, engine.fetches)
}

func TestIssueCredentialFetchesTheSecretAfterCommit(t *testing.T) {
	t.Parallel()

	// arrange
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	clk, _ := clock.NewMockClock(now)
	sessionID := model.AccessSessionID{1}
	ticket := credentialClaimTicket()
	unit := &fakeCredentialClaim{result: ticket}
	engine := &fakeEngine{values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	sessions := NewAccessSessions(unit, engines, clk)
	checks := 0
	sessions.authorize = func(_ context.Context, userID model.UserID, assetID model.AssetID) bool {
		checks++

		assert.True(t, unit.commitCalled)
		assert.Zero(t, engine.fetches)
		assert.Equal(t, ticket.UserID, userID)
		assert.Equal(t, ticket.AssetID, assetID)

		return true
	}

	// act
	password, err := sessions.IssueCredential(t.Context(), sessionID, ticket.PreparedTarget.HostKey)

	// assert
	require.NoError(t, err)
	assert.True(t, unit.commitCalled)
	assert.Equal(t, sessionID, unit.sessionID)
	assert.Equal(t, now, unit.now)
	assert.Equal(t, "the password", string(password.Reveal()))
	assert.Equal(t, 1, checks)
	assert.Equal(t, 1, engine.fetches)
}

func credentialClaimTicket() model.Ticket {
	return model.Ticket{
		ID:      model.TicketID{2},
		UserID:  model.UserID{3},
		AssetID: model.AssetID{4},
		PreparedTarget: model.SSHTarget{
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

// fakeCredentialClaim implements a unit of work for one credential claim.
// Calls unrelated to credential claims are unexpected in these tests.
type fakeCredentialClaim struct {
	result       model.Ticket
	commitErr    error
	destination  *model.Ticket
	sessionID    model.AccessSessionID
	now          time.Time
	commitCalled bool
}

func (f *fakeCredentialClaim) NewUnit() model.Unit {
	return f
}

func (f *fakeCredentialClaim) Users() model.UserReadWriter {
	panic("unexpected Users call")
}

func (f *fakeCredentialClaim) Sessions() model.SessionReadWriter {
	panic("unexpected Sessions call")
}

func (f *fakeCredentialClaim) Projects() model.ProjectReadWriter {
	panic("unexpected Projects call")
}

func (f *fakeCredentialClaim) Roles() model.RoleReadWriter {
	panic("unexpected Roles call")
}

func (f *fakeCredentialClaim) Assets() model.AssetReadWriter {
	panic("unexpected Assets call")
}

func (f *fakeCredentialClaim) Bindings() model.BindingReadWriter {
	panic("unexpected Bindings call")
}

func (f *fakeCredentialClaim) Tickets() model.TicketReadWriter {
	return f
}

func (f *fakeCredentialClaim) Add(_ *model.Ticket) {
	panic("unexpected Add call")
}

func (f *fakeCredentialClaim) Redeem(_ model.TicketID, _ model.AccessSessionID, _ time.Time, _ *model.Ticket) {
	panic("unexpected Redeem call")
}

func (f *fakeCredentialClaim) IssueCredential(sessionID model.AccessSessionID, now time.Time, ticket *model.Ticket) {
	f.sessionID = sessionID
	f.now = now
	f.destination = ticket
}

func (f *fakeCredentialClaim) Commit(_ context.Context) error {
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
	unit := &fakeCredentialClaim{result: ticket}
	engine := &fakeEngine{values: map[secretengine.Reference][]byte{"reference-1": []byte("the password")}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"another-engine": engine})
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	sessions := NewAccessSessions(unit, engines, clk)

	// act
	password, err := sessions.IssueCredential(t.Context(), model.AccessSessionID{1}, ticket.PreparedTarget.HostKey)

	// assert
	require.ErrorIs(t, err, secretengine.ErrUnknownEngine)
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.Zero(t, engine.fetches)
}

func TestIssueCredentialReturnsTheErrorFromFetchingThePassword(t *testing.T) {
	t.Parallel()

	// arrange
	ticket := credentialClaimTicket()
	unit := &fakeCredentialClaim{result: ticket}
	engine := &fakeEngine{values: map[secretengine.Reference][]byte{}}
	engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
	clk, _ := clock.NewMockClock(time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	sessions := NewAccessSessions(unit, engines, clk)

	// act
	password, err := sessions.IssueCredential(t.Context(), model.AccessSessionID{1}, ticket.PreparedTarget.HostKey)

	// assert
	require.ErrorIs(t, err, secretengine.ErrNotFound)
	assert.Contains(t, err.Error(), ticket.AssetID.String())
	assert.Empty(t, password.Reveal())
	assert.True(t, unit.commitCalled)
	assert.Equal(t, 1, engine.fetches)
}
