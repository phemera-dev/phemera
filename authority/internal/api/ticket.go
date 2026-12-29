package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/phemera-dev/phemera/authority/internal/model"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

// Tickets issues admission tickets for assets.
type Tickets interface {
	Create(ctx context.Context, userID model.UserID, assetID model.AssetID) (*model.Ticket, error)
}

// TicketService issues admission tickets. A user needs one to open a session
// to an asset.
type TicketService struct {
	tickets               Tickets
	sessionGatewayAddress string
}

// NewTicketService returns a TicketService.
func NewTicketService(tickets Tickets, sessionGatewayAddress string) *TicketService {
	return &TicketService{tickets: tickets, sessionGatewayAddress: sessionGatewayAddress}
}

// CreateTicket issues a ticket to the authenticated user for the asset.
func (s *TicketService) CreateTicket(
	ctx context.Context,
	req *connect.Request[authorityv1.CreateTicketRequest],
) (*connect.Response[authorityv1.CreateTicketResponse], error) {
	signedInUserID, err := signedInUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	assetID, err := uuid.Parse(req.Msg.GetAssetId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("asset_id must be a UUID"))
	}

	ticket, err := s.tickets.Create(ctx, signedInUserID, model.AssetID(assetID))
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(&authorityv1.CreateTicketResponse{
		Id:                    ticket.ID.String(),
		AssetId:               ticket.AssetID.String(),
		UserId:                ticket.UserID.String(),
		SessionGatewayAddress: s.sessionGatewayAddress,
	}), nil
}
