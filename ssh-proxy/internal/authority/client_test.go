package authority_test

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/authority"
)

const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

func TestPrepareSessionSendsTheTicket(t *testing.T) {
	t.Parallel()

	// arrange
	api := &workerSessions{prepared: preparedSession(22)}
	client := authority.NewClientWith(api)

	// act
	_, err := client.PrepareSession(t.Context(), secret.New("the-ticket"))

	// assert
	require.NoError(t, err)
	assert.Equal(t, "the-ticket", api.prepareRequest.GetTicket())
}

func TestPrepareSessionReturnsTheHostThatTheAuthorityNames(t *testing.T) {
	t.Parallel()

	// arrange
	client := authority.NewClientWith(&workerSessions{prepared: preparedSession(2222)})

	// act
	session, err := client.PrepareSession(t.Context(), secret.New("the-ticket"))

	// assert
	require.NoError(t, err)
	assert.Equal(t, authority.PreparedSession{
		Host:     "bastion.example",
		Port:     2222,
		UserName: "deploy",
		HostKey:  hostKey,
	}, session)
}

func TestPrepareSessionFailsForAPortThatIsNoTCPPort(t *testing.T) {
	t.Parallel()

	tests := map[string]uint32{
		"zero":     0,
		"too high": 65536,
	}

	for name, port := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			client := authority.NewClientWith(&workerSessions{prepared: preparedSession(port)})

			// act
			_, err := client.PrepareSession(t.Context(), secret.New("the-ticket"))

			// assert
			require.ErrorContains(t, err, "is no TCP port")
		})
	}
}

func TestPrepareSessionFailsForAnAnswerThatLacksAPartOfTheHost(t *testing.T) {
	t.Parallel()

	tests := map[string]func(*authorityinternalv1.PrepareSessionResponse){
		"host":      func(answer *authorityinternalv1.PrepareSessionResponse) { answer.Host = "" },
		"user name": func(answer *authorityinternalv1.PrepareSessionResponse) { answer.UserName = "" },
		"host key":  func(answer *authorityinternalv1.PrepareSessionResponse) { answer.HostKey = "" },
	}

	for name, remove := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			answer := preparedSession(22)
			remove(answer)

			client := authority.NewClientWith(&workerSessions{prepared: answer})

			// act
			_, err := client.PrepareSession(t.Context(), secret.New("the-ticket"))

			// assert
			require.EqualError(t, err, "the authority's answer lacks the host, the user name or the host key")
		})
	}
}

func TestPrepareSessionFailsWhenTheAuthorityRefusesTheTicket(t *testing.T) {
	t.Parallel()

	// arrange
	refusal := connect.NewError(connect.CodePermissionDenied, errors.New("the ticket is unknown"))
	client := authority.NewClientWith(&workerSessions{err: refusal})

	// act
	_, err := client.PrepareSession(t.Context(), secret.New("the-ticket"))

	// assert
	require.ErrorIs(t, err, refusal)
}

func TestIssueSessionCredentialSendsTheTicketAndTheObservedHostKey(t *testing.T) {
	t.Parallel()

	// arrange
	api := &workerSessions{credential: passwordCredential("correct horse")}
	client := authority.NewClientWith(api)

	// act
	_, err := client.IssueSessionCredential(t.Context(), secret.New("the-ticket"), hostKey)

	// assert
	require.NoError(t, err)
	assert.Equal(t, "the-ticket", api.issueRequest.GetTicket())
	assert.Equal(t, hostKey, api.issueRequest.GetObservedHostKey())
}

func TestIssueSessionCredentialReturnsThePassword(t *testing.T) {
	t.Parallel()

	// arrange
	client := authority.NewClientWith(&workerSessions{credential: passwordCredential("correct horse")})

	// act
	password, err := client.IssueSessionCredential(t.Context(), secret.New("the-ticket"), hostKey)

	// assert
	require.NoError(t, err)
	assert.Equal(t, "correct horse", password.Reveal())
}

func TestIssueSessionCredentialFailsForAnAnswerWithoutAPassword(t *testing.T) {
	t.Parallel()

	tests := map[string]*authorityinternalv1.IssueSessionCredentialResponse{
		"no credential":     {},
		"an empty password": passwordCredential(""),
	}

	for name, answer := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			client := authority.NewClientWith(&workerSessions{credential: answer})

			// act
			_, err := client.IssueSessionCredential(t.Context(), secret.New("the-ticket"), hostKey)

			// assert
			require.EqualError(t, err, "the authority returned no password")
		})
	}
}

func TestIssueSessionCredentialFailsWhenTheAuthorityRefuses(t *testing.T) {
	t.Parallel()

	// arrange
	refusal := connect.NewError(connect.CodePermissionDenied, errors.New("the host key is another one"))
	client := authority.NewClientWith(&workerSessions{err: refusal})

	// act
	_, err := client.IssueSessionCredential(t.Context(), secret.New("the-ticket"), hostKey)

	// assert
	require.ErrorIs(t, err, refusal)
}

func preparedSession(port uint32) *authorityinternalv1.PrepareSessionResponse {
	return &authorityinternalv1.PrepareSessionResponse{
		Host:     "bastion.example",
		Port:     port,
		UserName: "deploy",
		HostKey:  hostKey,
	}
}

func passwordCredential(password string) *authorityinternalv1.IssueSessionCredentialResponse {
	return &authorityinternalv1.IssueSessionCredentialResponse{
		Credential: &authorityinternalv1.IssueSessionCredentialResponse_Password{Password: password},
	}
}

// workerSessions stands in for the authority's WorkerSessionService. It
// answers with what it holds and keeps the request of each call.
type workerSessions struct {
	prepared   *authorityinternalv1.PrepareSessionResponse
	credential *authorityinternalv1.IssueSessionCredentialResponse
	err        error

	prepareRequest *authorityinternalv1.PrepareSessionRequest
	issueRequest   *authorityinternalv1.IssueSessionCredentialRequest
}

func (w *workerSessions) PrepareSession(
	_ context.Context,
	request *connect.Request[authorityinternalv1.PrepareSessionRequest],
) (*connect.Response[authorityinternalv1.PrepareSessionResponse], error) {
	w.prepareRequest = request.Msg

	if w.err != nil {
		return nil, w.err
	}

	return connect.NewResponse(w.prepared), nil
}

func (w *workerSessions) IssueSessionCredential(
	_ context.Context,
	request *connect.Request[authorityinternalv1.IssueSessionCredentialRequest],
) (*connect.Response[authorityinternalv1.IssueSessionCredentialResponse], error) {
	w.issueRequest = request.Msg

	if w.err != nil {
		return nil, w.err
	}

	return connect.NewResponse(w.credential), nil
}
