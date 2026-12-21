package api

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
)

type checkTicketFunc func(context.Context, model.TicketID) error

func (f checkTicketFunc) Check(ctx context.Context, id model.TicketID) error {
	return f(ctx, id)
}

func TestCheckTicketReturnsTheAdmissionDecision(t *testing.T) {
	t.Parallel()

	id := model.TicketID(uuid.MustParse("00000000-0000-4000-8000-000000000001"))

	for name, test := range map[string]struct {
		err   error
		valid bool
	}{
		"valid":                       {valid: true},
		"unknown expired or redeemed": {err: model.ErrTicketNotRedeemable},
		"revoked":                     {err: service.ErrAssetAccessDenied},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			checks := 0
			handler := NewTicketValidationService(checkTicketFunc(func(_ context.Context, got model.TicketID) error {
				checks++

				assert.Equal(t, id, got)

				return test.err
			}))

			// act
			response, err := handler.CheckTicket(t.Context(), connect.NewRequest(&authorityinternalv1.CheckTicketRequest{Ticket: id.String()}))

			// assert
			require.NoError(t, err)
			assert.Equal(t, test.valid, response.Msg.GetValid())
			assert.Equal(t, 1, checks)
		})
	}
}

func TestCheckTicketRejectsMalformedID(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewTicketValidationService(nil)
	request := connect.NewRequest(&authorityinternalv1.CheckTicketRequest{Ticket: "invalid"})

	// act
	response, err := handler.CheckTicket(t.Context(), request)

	// assert
	require.NoError(t, err)
	assert.False(t, response.Msg.GetValid())
}

func TestCheckTicketFailsWhenTheStoreIsUnavailable(t *testing.T) {
	t.Parallel()

	// arrange
	id := model.TicketID(uuid.MustParse("00000000-0000-4000-8000-000000000001"))
	handler := NewTicketValidationService(checkTicketFunc(func(context.Context, model.TicketID) error {
		return errors.New("database unavailable")
	}))
	request := connect.NewRequest(&authorityinternalv1.CheckTicketRequest{Ticket: id.String()})

	// act
	response, err := handler.CheckTicket(t.Context(), request)

	// assert
	require.Error(t, err)
	assert.Nil(t, response)
}
