package authority_test

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/ticket"
	"github.com/phemera-dev/phemera/session-gateway/internal/authority"
)

func TestCheckSendsTheTicket(t *testing.T) {
	t.Parallel()

	// arrange
	api := &ticketValidation{response: connect.NewResponse(&authorityinternalv1.CheckTicketResponse{Valid: true})}
	client := authority.NewClientWith(api)

	// act
	err := client.Check(t.Context(), secret.New("the-ticket"))

	// assert
	require.NoError(t, err)
	require.NotNil(t, api.request)
	assert.Equal(t, "the-ticket", api.request.GetTicket())
	assert.Equal(t, 1, api.calls)
}

func TestCheckAcceptsAValidTicket(t *testing.T) {
	t.Parallel()

	// arrange
	client := authority.NewClientWith(&ticketValidation{response: connect.NewResponse(&authorityinternalv1.CheckTicketResponse{Valid: true})})

	// act
	err := client.Check(t.Context(), secret.New("the-ticket"))

	// assert
	require.NoError(t, err)
}

func TestCheckFailsWhenTheAuthorityRefusesTheTicket(t *testing.T) {
	t.Parallel()

	// arrange
	client := authority.NewClientWith(&ticketValidation{response: connect.NewResponse(&authorityinternalv1.CheckTicketResponse{})})

	// act
	err := client.Check(t.Context(), secret.New("the-ticket"))

	// assert
	require.ErrorIs(t, err, ticket.ErrInvalid)
}

func TestCheckFailsWhenTheAuthorityIsUnavailable(t *testing.T) {
	t.Parallel()

	// arrange
	failure := connect.NewError(connect.CodeUnavailable, errors.New("authority unavailable"))
	client := authority.NewClientWith(&ticketValidation{err: failure})

	// act
	err := client.Check(t.Context(), secret.New("the-ticket"))

	// assert
	require.Error(t, err)
	assert.NotErrorIs(t, err, ticket.ErrInvalid)
}

func TestCheckErrorOmitsTheTicket(t *testing.T) {
	t.Parallel()

	// arrange
	failure := connect.NewError(connect.CodeUnavailable, errors.New("the-ticket"))
	client := authority.NewClientWith(&ticketValidation{err: failure})

	// act
	err := client.Check(t.Context(), secret.New("the-ticket"))

	// assert
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "the-ticket")
}

func TestCheckFailsForAnAnswerWithoutADecision(t *testing.T) {
	t.Parallel()

	tests := map[string]*connect.Response[authorityinternalv1.CheckTicketResponse]{
		"no response": nil,
		"no message":  {},
	}

	for name, response := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			client := authority.NewClientWith(&ticketValidation{response: response})

			// act
			err := client.Check(t.Context(), secret.New("the-ticket"))

			// assert
			require.Error(t, err)
			assert.NotErrorIs(t, err, ticket.ErrInvalid)
		})
	}
}

type ticketValidation struct {
	response *connect.Response[authorityinternalv1.CheckTicketResponse]
	err      error
	request  *authorityinternalv1.CheckTicketRequest
	calls    int
}

func (v *ticketValidation) CheckTicket(
	_ context.Context,
	request *connect.Request[authorityinternalv1.CheckTicketRequest],
) (*connect.Response[authorityinternalv1.CheckTicketResponse], error) {
	v.request = request.Msg
	v.calls++

	return v.response, v.err
}
