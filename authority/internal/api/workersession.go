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

// WorkerSessionService is the internal API for worker session setup.
// Gateways must not receive target credentials.
type WorkerSessionService struct {
	ticketRedemptions *service.TicketRedemptions
}

// NewWorkerSessionService returns a WorkerSessionService.
func NewWorkerSessionService(ticketRedemptions *service.TicketRedemptions) *WorkerSessionService {
	return &WorkerSessionService{ticketRedemptions: ticketRedemptions}
}

// PrepareSession redeems the ticket and returns the SSH host of its asset.
func (s *WorkerSessionService) PrepareSession(
	ctx context.Context,
	req *connect.Request[authorityinternalv1.PrepareSessionRequest],
) (*connect.Response[authorityinternalv1.PrepareSessionResponse], error) {
	// Tickets are currently opaque UUIDs.
	ticketID, err := uuid.Parse(req.Msg.GetTicket())
	if err != nil {
		return nil, clientError(model.ErrTicketNotRedeemable)
	}

	prepared, err := s.ticketRedemptions.Prepare(ctx, model.TicketID(ticketID))
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(&authorityinternalv1.PrepareSessionResponse{
		Host:     prepared.HostAddress,
		Port:     uint32(prepared.Port),
		UserName: prepared.UserName,
		HostKey:  prepared.HostKey,
	}), nil
}

// IssueSessionCredential returns the password after host-key verification.
func (s *WorkerSessionService) IssueSessionCredential(
	ctx context.Context,
	req *connect.Request[authorityinternalv1.IssueSessionCredentialRequest],
) (*connect.Response[authorityinternalv1.IssueSessionCredentialResponse], error) {
	ticketID, err := uuid.Parse(req.Msg.GetTicket())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("ticket must be a UUID"))
	}

	password, err := s.ticketRedemptions.IssueCredential(ctx, model.TicketID(ticketID), req.Msg.GetObservedHostKey())
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(&authorityinternalv1.IssueSessionCredentialResponse{
		Credential: &authorityinternalv1.IssueSessionCredentialResponse_Password{Password: string(password.Reveal())},
	}), nil
}
