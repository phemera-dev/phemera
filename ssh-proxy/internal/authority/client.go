package authority

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"

	"connectrpc.com/connect"

	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1/authorityinternalv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
)

var errNoPassword = errors.New("the authority returned no password")

// Client makes the ssh-proxy's calls on the internal API of an authority.
type Client struct {
	sessions authorityinternalv1connect.WorkerSessionServiceClient
}

// NewClient returns a Client for the internal API at address, which is a host
// and port. It checks the authority's certificate against the CAs that the
// system trusts.
func NewClient(address string) *Client {
	// The internal API only serves TLS.
	return NewClientWith(authorityinternalv1connect.NewWorkerSessionServiceClient(http.DefaultClient, "https://"+address))
}

// NewClientWith returns a Client that makes its calls with sessions.
func NewClientWith(sessions authorityinternalv1connect.WorkerSessionServiceClient) *Client {
	return &Client{sessions: sessions}
}

// PrepareSession redeems the ticket and returns the SSH host that the
// authority names for it.
func (c *Client) PrepareSession(ctx context.Context, ticket secret.String) (PreparedSession, error) {
	response, err := c.sessions.PrepareSession(ctx, connect.NewRequest(&authorityinternalv1.PrepareSessionRequest{
		Ticket: ticket.Reveal(),
	}))
	if err != nil {
		return PreparedSession{}, err
	}

	port := response.Msg.GetPort()
	if port < 1 || port > math.MaxUint16 {
		return PreparedSession{}, fmt.Errorf("the authority returned %d as the host's port, which is no TCP port", port)
	}

	return PreparedSession{
		Host:     response.Msg.GetHost(),
		Port:     uint16(port),
		UserName: response.Msg.GetUserName(),
		HostKey:  response.Msg.GetHostKey(),
	}, nil
}

// IssueSessionCredential returns the password that the authority issues for
// the ticket's session, after the authority compared observedHostKey with the
// host key it expects.
func (c *Client) IssueSessionCredential(ctx context.Context, ticket secret.String, observedHostKey string) (secret.String, error) {
	response, err := c.sessions.IssueSessionCredential(ctx, connect.NewRequest(&authorityinternalv1.IssueSessionCredentialRequest{
		Ticket:          ticket.Reveal(),
		ObservedHostKey: observedHostKey,
	}))
	if err != nil {
		return secret.String{}, err
	}

	password, ok := response.Msg.GetCredential().(*authorityinternalv1.IssueSessionCredentialResponse_Password)
	if !ok {
		return secret.String{}, errNoPassword
	}

	return secret.New(password.Password), nil
}
