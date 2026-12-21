package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
)

type ticketChecker interface {
	Check(context.Context, model.TicketID) error
}

// TicketValidationService checks admission tickets
type TicketValidationService struct {
	tickets ticketChecker
}

// NewTicketValidationService returns a TicketValidationService
func NewTicketValidationService(tickets ticketChecker) *TicketValidationService {
	return &TicketValidationService{tickets: tickets}
}

// CheckTicket validates a ticket without redeeming it
func (s *TicketValidationService) CheckTicket(ctx context.Context, req *connect.Request[authorityinternalv1.CheckTicketRequest]) (*connect.Response[authorityinternalv1.CheckTicketResponse], error) {
	id, err := uuid.Parse(req.Msg.GetTicket())
	if err != nil || id.String() != req.Msg.GetTicket() {
		return connect.NewResponse(&authorityinternalv1.CheckTicketResponse{}), nil
	}

	err = s.tickets.Check(ctx, model.TicketID(id))
	switch {
	case err == nil:
		return connect.NewResponse(&authorityinternalv1.CheckTicketResponse{Valid: true}), nil
	case errors.Is(err, model.ErrTicketNotRedeemable), errors.Is(err, service.ErrAssetAccessDenied), errors.Is(err, model.ErrAssetNotFound), errors.Is(err, model.ErrUserNotFound):
		return connect.NewResponse(&authorityinternalv1.CheckTicketResponse{}), nil
	default:
		return nil, clientError(err)
	}
}
