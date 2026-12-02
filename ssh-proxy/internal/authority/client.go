package authority

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"

	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
)

// Client makes the ssh-proxy's calls to the authority's internal API.
type Client struct {
	sessions authorityv1connect.GatewaySessionServiceClient
}

var _ Sessions = (*Client)(nil)

// NewClient returns a Client that calls the internal API at address, like
// "https://authority.example.com:8081", with httpClient. NewHTTPClient
// returns a fitting one.
func NewClient(httpClient *http.Client, address string) *Client {
	return &Client{sessions: authorityv1connect.NewGatewaySessionServiceClient(httpClient, address)}
}

// PrepareSession redeems the ticket at the authority. It returns an error for
// an answer that misses a value or holds one that the ssh-proxy can't use,
// so a session never connects to a host that the authority didn't name.
func (c *Client) PrepareSession(ctx context.Context, ticket secret.String) (PreparedSession, error) {
	response, err := c.sessions.PrepareSession(ctx, connect.NewRequest(&authorityv1.PrepareSessionRequest{
		Ticket: ticket.Reveal(),
	}))
	if err != nil {
		return PreparedSession{}, fmt.Errorf("redeeming the ticket at the authority: %w", err)
	}

	return preparedSession(response.Msg)
}

func preparedSession(message *authorityv1.PrepareSessionResponse) (PreparedSession, error) {
	_, err := uuid.Parse(message.GetSessionId())
	if err != nil {
		return PreparedSession{}, errors.New("the authority returned a session ID that isn't a UUID")
	}

	port := message.GetPort()
	if port == 0 || port > math.MaxUint16 {
		return PreparedSession{}, fmt.Errorf("session %s: the authority returned the invalid port %d", message.GetSessionId(), port)
	}

	if message.GetHost() == "" || message.GetUserName() == "" {
		return PreparedSession{}, fmt.Errorf("session %s: the authority returned no host or no user name", message.GetSessionId())
	}

	_, _, _, _, err = ssh.ParseAuthorizedKey([]byte(message.GetHostKey()))
	if err != nil {
		return PreparedSession{}, fmt.Errorf("session %s: the authority returned a host key that isn't a public key", message.GetSessionId())
	}

	return PreparedSession{
		SessionID: SessionID(message.GetSessionId()),
		Host:      message.GetHost(),
		Port:      uint16(port),
		UserName:  message.GetUserName(),
		HostKey:   message.GetHostKey(),
	}, nil
}

// IssueSessionCredential asks the authority for the session's password. The
// authority refuses if observedHostKey isn't the asset's host key.
func (c *Client) IssueSessionCredential(ctx context.Context, sessionID SessionID, observedHostKey string) (secret.String, error) {
	response, err := c.sessions.IssueSessionCredential(ctx, connect.NewRequest(&authorityv1.IssueSessionCredentialRequest{
		SessionId:       string(sessionID),
		ObservedHostKey: observedHostKey,
	}))
	if err != nil {
		return secret.String{}, fmt.Errorf("getting the session's password from the authority: %w", err)
	}

	password := response.Msg.GetPassword()
	if password == "" {
		return secret.String{}, errors.New("the authority returned no password for the session")
	}

	return secret.New(password), nil
}
