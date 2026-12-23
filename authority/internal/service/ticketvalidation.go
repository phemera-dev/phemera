package service

import (
	"context"
	"time"

	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

type redeemableTicketReader interface {
	FindRedeemable(ctx context.Context, id model.TicketID, now time.Time) (model.Ticket, error)
}

// TicketValidation checks tickets without redeeming them
type TicketValidation struct {
	tickets    redeemableTicketReader
	authorizer assetAccessAuthorizer
	clk        clock.Service
}

// NewTicketValidation returns a TicketValidation service
func NewTicketValidation(tickets redeemableTicketReader, authorizer assetAccessAuthorizer, clk clock.Service) *TicketValidation {
	return &TicketValidation{tickets: tickets, authorizer: authorizer, clk: clk}
}

// Check validates the ticket and current SSH asset access
func (c *TicketValidation) Check(ctx context.Context, id model.TicketID) error {
	ticket, err := c.tickets.FindRedeemable(ctx, id, c.clk.Now())
	if err != nil {
		return err
	}

	asset, err := c.authorizer.authorizeAssetAccess(ctx, ticket.UserID, ticket.AssetID)
	if err != nil {
		return err
	}

	_, err = sshTarget(asset)

	return err
}
