package service

import (
	"context"
	"errors"
	"time"

	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

// ErrAssetAccessDenied means the user may not access the requested asset.
var ErrAssetAccessDenied = errors.New("access to the asset is denied")

// TicketLifetime limits redemption and credential claims from ticket issuance.
const TicketLifetime = time.Minute

// Tickets issues tickets for asset access requests.
type Tickets struct {
	units model.UnitFactory
	clk   clock.Service
}

// NewTickets returns a ticket service.
func NewTickets(units model.UnitFactory, clk clock.Service) *Tickets {
	return &Tickets{units: units, clk: clk}
}

// Create records the authenticated user's request and returns the committed ticket.
func (t *Tickets) Create(ctx context.Context, userID model.UserID, assetID model.AssetID) (*model.Ticket, error) {
	if !bindingsAllowAssetAccess(ctx, userID, assetID) {
		return nil, ErrAssetAccessDenied
	}

	id, err := model.NewTicketID()
	if err != nil {
		return nil, err
	}

	now := t.clk.Now()
	ticket := &model.Ticket{
		ID:        id,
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

// TODO: Check asset access against the user's role bindings. Currently allows all requests.
func bindingsAllowAssetAccess(_ context.Context, _ model.UserID, _ model.AssetID) bool {
	return true
}
