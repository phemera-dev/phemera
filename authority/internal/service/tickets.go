package service

import (
	"context"
	"time"

	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

// TicketLifetime limits redemption and credential claims from ticket issuance.
const TicketLifetime = time.Minute

// Tickets issues tickets for asset access requests.
type Tickets struct {
	authorizer assetAccessAuthorizer
	units      model.UnitFactory
	clk        clock.Service
}

// NewTickets returns a ticket service.
func NewTickets(authorizer assetAccessAuthorizer, units model.UnitFactory, clk clock.Service) *Tickets {
	return &Tickets{authorizer: authorizer, units: units, clk: clk}
}

// Create records the authenticated user's request and returns the committed
// ticket. It returns ErrAssetAccessDenied if no role of the user selects the
// asset or the asset doesn't exist.
func (t *Tickets) Create(ctx context.Context, userID model.UserID, assetID model.AssetID) (*model.Ticket, error) {
	_, err := t.authorizer.authorizeAssetAccess(ctx, userID, assetID)
	if err != nil {
		return nil, err
	}

	ticketID, err := model.NewTicketID()
	if err != nil {
		return nil, err
	}

	now := t.clk.Now()
	ticket := &model.Ticket{
		ID:        ticketID,
		AssetID:   assetID,
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: now.Add(TicketLifetime),
	}
	unit := t.units.NewUnit()
	unit.Tickets().Add(ticket)

	err = unit.Commit(ctx)
	if err != nil {
		return nil, err
	}

	return ticket, nil
}
