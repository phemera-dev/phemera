package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

// GatewaySessionService opens the sessions that tickets allow, for gateways.
// Only the internal API serves it.
type GatewaySessionService struct {
	sessions *service.GatewaySessions
}

// NewGatewaySessionService returns a GatewaySessionService.
func NewGatewaySessionService(sessions *service.GatewaySessions) *GatewaySessionService {
	return &GatewaySessionService{sessions: sessions}
}

// PrepareSession redeems the ticket and returns the SSH host of its asset.
func (s *GatewaySessionService) PrepareSession(
	ctx context.Context,
	req *connect.Request[authorityv1.PrepareSessionRequest],
) (*connect.Response[authorityv1.PrepareSessionResponse], error) {
	// For now a ticket is the ticket's ID. Any other value is no ticket.
	ticketID, err := uuid.Parse(req.Msg.GetTicket())
	if err != nil {
		return nil, clientError(model.ErrTicketNotRedeemable)
	}

	session, err := s.sessions.Prepare(ctx, model.TicketID(ticketID))
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(&authorityv1.PrepareSessionResponse{
		SessionId: session.ID.String(),
		Host:      session.Target.Host,
		Port:      uint32(session.Target.Port),
		UserName:  session.Target.UserName,
		HostKey:   session.Target.HostKey,
	}), nil
}

// IssueSessionCredential returns the password that the session logs in to
// its host with, if the host presented the asset's host key.
func (s *GatewaySessionService) IssueSessionCredential(
	ctx context.Context,
	req *connect.Request[authorityv1.IssueSessionCredentialRequest],
) (*connect.Response[authorityv1.IssueSessionCredentialResponse], error) {
	sessionID, err := uuid.Parse(req.Msg.GetSessionId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("session_id must be a UUID"))
	}

	password, err := s.sessions.IssueCredential(ctx, model.GatewaySessionID(sessionID), req.Msg.GetObservedHostKey())
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(&authorityv1.IssueSessionCredentialResponse{
		Credential: &authorityv1.IssueSessionCredentialResponse_Password{Password: string(password.Reveal())},
	}), nil
}
