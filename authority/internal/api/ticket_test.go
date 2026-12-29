package api

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

const ticketAssetID = "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13"

func TestCreateTicketRequestRefusesAnAssetIDThatIsNoUUID(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.CreateTicketRequest{AssetId: "not a UUID"})

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "asset_id")
}

func TestCreateTicketFailsIfTheCallHasNoLoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewTicketService(nil, "gateway.example:443")
	request := connect.NewRequest(&authorityv1.CreateTicketRequest{AssetId: ticketAssetID})

	// act
	_, err := handler.CreateTicket(t.Context(), request)

	// assert
	assert.ErrorIs(t, err, errNoLoginSession)
}

func TestCreateTicketRefusesAnAssetIDThatNoInterceptorChecked(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewTicketService(nil, "gateway.example:443")
	request := connect.NewRequest(&authorityv1.CreateTicketRequest{AssetId: "not a UUID"})

	// act
	_, err := handler.CreateTicket(signedInContext(t), request)

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestCreateTicketIssuesTheTicketToTheUserOfTheLoginSessionForTheAssetOfTheRequest(t *testing.T) {
	t.Parallel()

	// arrange
	ctx := signedInContext(t)
	loginSession, err := loginSessionFromContext(ctx)
	require.NoError(t, err)

	tickets := &fakeTickets{issued: &model.Ticket{}}
	handler := NewTicketService(tickets, "gateway.example:443")
	request := connect.NewRequest(&authorityv1.CreateTicketRequest{AssetId: ticketAssetID})

	// act
	_, err = handler.CreateTicket(ctx, request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, loginSession.UserID, tickets.userID)
	assert.Equal(t, ticketAssetID, tickets.assetID.String())
}

func TestCreateTicketReturnsTheTicketThatWasIssued(t *testing.T) {
	t.Parallel()

	// arrange
	issued := &model.Ticket{ID: model.TicketID{1}, AssetID: model.AssetID{2}, UserID: model.UserID{3}}
	handler := NewTicketService(&fakeTickets{issued: issued}, "gateway.example:443")
	request := connect.NewRequest(&authorityv1.CreateTicketRequest{AssetId: ticketAssetID})

	// act
	response, err := handler.CreateTicket(signedInContext(t), request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, issued.ID.String(), response.Msg.GetId())
	assert.Equal(t, issued.AssetID.String(), response.Msg.GetAssetId())
	assert.Equal(t, issued.UserID.String(), response.Msg.GetUserId())
	assert.Equal(t, "gateway.example:443", response.Msg.GetSessionGatewayAddress())
}

func TestCreateTicketAnswersPermissionDeniedWhenAccessToTheAssetIsDenied(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewTicketService(&fakeTickets{err: service.ErrAssetAccessDenied}, "gateway.example:443")
	request := connect.NewRequest(&authorityv1.CreateTicketRequest{AssetId: ticketAssetID})

	// act
	_, err := handler.CreateTicket(signedInContext(t), request)

	// assert
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.EqualError(t, err, "permission_denied: access to the asset is denied")
}

type fakeTickets struct {
	issued *model.Ticket
	err    error

	userID  model.UserID
	assetID model.AssetID
}

func (f *fakeTickets) Create(_ context.Context, userID model.UserID, assetID model.AssetID) (*model.Ticket, error) {
	f.userID = userID
	f.assetID = assetID

	return f.issued, f.err
}
