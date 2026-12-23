// Package authority provides the internal authority client
package authority

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1/authorityinternalv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/ticket"
)

var errCheckFailed = errors.New("checking the ticket with the authority failed")

// Client checks tickets without redeeming them
type Client struct {
	validation authorityinternalv1connect.TicketValidationServiceClient
}

// NewClient returns an HTTPS client for address (host:port)
// Redirects are disabled
func NewClient(address string) *Client {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	return NewClientWith(authorityinternalv1connect.NewTicketValidationServiceClient(client, "https://"+address))
}

// NewClientWith returns a client using the given RPC client
func NewClientWith(validation authorityinternalv1connect.TicketValidationServiceClient) *Client {
	return &Client{validation: validation}
}

// Check returns ticket.ErrInvalid on rejection
// Errors never include the ticket
func (c *Client) Check(ctx context.Context, admissionTicket secret.String) error {
	response, err := c.validation.CheckTicket(ctx, connect.NewRequest(&authorityinternalv1.CheckTicketRequest{
		Ticket: admissionTicket.Reveal(),
	}))
	if err != nil || response == nil || response.Msg == nil {
		return errCheckFailed
	}

	if !response.Msg.GetValid() {
		return ticket.ErrInvalid
	}

	return nil
}
