package authority_test

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/authority"
)

const (
	testTicket    = "4f1c2a7e-9d3b-4c8a-b5e6-1a2b3c4d5e6f"
	testSessionID = "0b9e8d7c-6a5f-4e3d-8c2b-1a0f9e8d7c6b"
	testHostKey   = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"
	testPassword  = "the password"
)

func TestPrepareSessionReturnsTheHostThatTheAuthorityNames(t *testing.T) {
	t.Parallel()

	// arrange
	fake := &fakeAuthority{prepared: validPrepared()}
	client := newClient(t, fake)

	// act
	session, err := client.PrepareSession(t.Context(), secret.New(testTicket))

	// assert
	require.NoError(t, err)
	assert.Equal(t, authority.PreparedSession{
		SessionID: testSessionID,
		Host:      "host.example.com",
		Port:      2222,
		UserName:  "deploy",
		HostKey:   testHostKey,
	}, session)
	assert.Equal(t, testTicket, fake.ticket)
}

func TestPrepareSessionFailsWhenTheAuthorityRefusesTheTicket(t *testing.T) {
	t.Parallel()

	// arrange
	fake := &fakeAuthority{prepareErr: connect.NewError(connect.CodePermissionDenied,
		errors.New("the ticket is unknown, expired or already redeemed"))}
	client := newClient(t, fake)

	// act
	_, err := client.PrepareSession(t.Context(), secret.New(testTicket))

	// assert
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.NotContains(t, err.Error(), testTicket)
}

func TestPrepareSessionRefusesAnAnswerThatTheSSHProxyCanNotUse(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		change  func(*authorityv1.PrepareSessionResponse)
		message string
	}{
		"session ID that isn't a UUID": {
			change:  func(r *authorityv1.PrepareSessionResponse) { r.SessionId = "session" },
			message: "the authority returned a session ID that isn't a UUID",
		},
		"no port": {
			change:  func(r *authorityv1.PrepareSessionResponse) { r.Port = 0 },
			message: "the authority returned the invalid port 0",
		},
		"port that is too high": {
			change:  func(r *authorityv1.PrepareSessionResponse) { r.Port = 65536 },
			message: "the authority returned the invalid port 65536",
		},
		"no host": {
			change:  func(r *authorityv1.PrepareSessionResponse) { r.Host = "" },
			message: "the authority returned no host or no user name",
		},
		"no user name": {
			change:  func(r *authorityv1.PrepareSessionResponse) { r.UserName = "" },
			message: "the authority returned no host or no user name",
		},
		"host key that isn't a public key": {
			change:  func(r *authorityv1.PrepareSessionResponse) { r.HostKey = "ssh-ed25519 AAAA" },
			message: "the authority returned a host key that isn't a public key",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			prepared := validPrepared()
			test.change(prepared)
			client := newClient(t, &fakeAuthority{prepared: prepared})

			// act
			_, err := client.PrepareSession(t.Context(), secret.New(testTicket))

			// assert
			require.ErrorContains(t, err, test.message)
		})
	}
}

func TestIssueSessionCredentialReturnsThePassword(t *testing.T) {
	t.Parallel()

	// arrange
	fake := &fakeAuthority{password: testPassword}
	client := newClient(t, fake)

	// act
	password, err := client.IssueSessionCredential(t.Context(), testSessionID, testHostKey)

	// assert
	require.NoError(t, err)
	assert.Equal(t, testPassword, password.Reveal())
	assert.Equal(t, testSessionID, fake.sessionID)
	assert.Equal(t, testHostKey, fake.observedHostKey)
}

func TestIssueSessionCredentialFailsWhenTheAuthorityRefusesTheHostKey(t *testing.T) {
	t.Parallel()

	// arrange
	fake := &fakeAuthority{issueErr: connect.NewError(connect.CodePermissionDenied,
		errors.New("the host presented another key than the asset's host key"))}
	client := newClient(t, fake)

	// act
	password, err := client.IssueSessionCredential(t.Context(), testSessionID, testHostKey)

	// assert
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.Empty(t, password.Reveal())
}

func TestIssueSessionCredentialFailsWithoutAPassword(t *testing.T) {
	t.Parallel()

	// arrange
	client := newClient(t, &fakeAuthority{})

	// act
	_, err := client.IssueSessionCredential(t.Context(), testSessionID, testHostKey)

	// assert
	require.EqualError(t, err, "the authority returned no password for the session")
}

func TestClientRefusesAnAuthorityThatAnotherCASigned(t *testing.T) {
	t.Parallel()

	// arrange
	_, handler := authorityv1connect.NewGatewaySessionServiceHandler(&fakeAuthority{prepared: validPrepared()})
	server := newTLSServer(t, handler)
	httpClient, err := authority.NewHTTPClient(writeOtherCAFile(t))
	require.NoError(t, err)

	client := authority.NewClient(httpClient, server.URL)

	// act
	_, err = client.PrepareSession(t.Context(), secret.New(testTicket))

	// assert
	require.ErrorContains(t, err, "certificate")
}

func validPrepared() *authorityv1.PrepareSessionResponse {
	return &authorityv1.PrepareSessionResponse{
		SessionId: testSessionID,
		Host:      "host.example.com",
		Port:      2222,
		UserName:  "deploy",
		HostKey:   testHostKey,
	}
}

func newClient(t *testing.T, fake *fakeAuthority) *authority.Client {
	t.Helper()

	_, handler := authorityv1connect.NewGatewaySessionServiceHandler(fake)
	server := newTLSServer(t, handler)
	httpClient, err := authority.NewHTTPClient(writeCAFile(t, server))
	require.NoError(t, err)

	return authority.NewClient(httpClient, server.URL)
}

// fakeAuthority answers like the authority's GatewaySessionService and
// records what it was asked.
type fakeAuthority struct {
	prepared   *authorityv1.PrepareSessionResponse
	prepareErr error
	password   string
	issueErr   error

	ticket          string
	sessionID       string
	observedHostKey string
}

func (f *fakeAuthority) PrepareSession(
	_ context.Context,
	req *connect.Request[authorityv1.PrepareSessionRequest],
) (*connect.Response[authorityv1.PrepareSessionResponse], error) {
	f.ticket = req.Msg.GetTicket()

	if f.prepareErr != nil {
		return nil, f.prepareErr
	}

	return connect.NewResponse(f.prepared), nil
}

func (f *fakeAuthority) IssueSessionCredential(
	_ context.Context,
	req *connect.Request[authorityv1.IssueSessionCredentialRequest],
) (*connect.Response[authorityv1.IssueSessionCredentialResponse], error) {
	f.sessionID = req.Msg.GetSessionId()
	f.observedHostKey = req.Msg.GetObservedHostKey()

	if f.issueErr != nil {
		return nil, f.issueErr
	}

	response := &authorityv1.IssueSessionCredentialResponse{}
	if f.password != "" {
		response.Credential = &authorityv1.IssueSessionCredentialResponse_Password{Password: f.password}
	}

	return connect.NewResponse(response), nil
}
