package gateway_test

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1/authorityinternalv1connect"
	"github.com/phemera-dev/phemera/session-gateway/internal/authority"
	"github.com/phemera-dev/phemera/session-gateway/internal/gateway"
)

const issuedTicket = "00000000-0000-4000-8000-000000000001"

type ticketAuthority struct{}

func (ticketAuthority) CheckTicket(_ context.Context, req *connect.Request[authorityinternalv1.CheckTicketRequest]) (*connect.Response[authorityinternalv1.CheckTicketResponse], error) {
	return connect.NewResponse(&authorityinternalv1.CheckTicketResponse{Valid: req.Msg.GetTicket() == issuedTicket}), nil
}

func newTicketAuthority(t *testing.T) *authority.Client {
	t.Helper()

	_, handler := authorityinternalv1connect.NewTicketValidationServiceHandler(ticketAuthority{})
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)

	return authority.NewClientWith(authorityinternalv1connect.NewTicketValidationServiceClient(server.Client(), server.URL))
}

func TestTicketAcceptedByAuthorityIsForwardedUnchanged(t *testing.T) {
	// arrange
	session := newTunnelWithChecker(t, newTicketAuthority(t))

	// act
	worker := session.connect(t, "Bearer "+issuedTicket, "")

	// assert
	line, err := bufio.NewReader(worker).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "phemera-session-v1 "+issuedTicket+"\n", line)
}

func TestTicketUnknownToAuthorityNeverReachesTheWorker(t *testing.T) {
	// arrange
	handler := gateway.New(rejectDial(t), clock.NewSystemClock(), newTicketAuthority(t))
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", "Bearer 00000000-0000-4000-8000-000000000002")

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Equal(t, http.StatusUnauthorized, response.Code)
	assert.Equal(t, "Bearer", response.Header().Get("WWW-Authenticate"))
}
