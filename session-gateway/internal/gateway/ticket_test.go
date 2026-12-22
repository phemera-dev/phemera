package gateway_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/The127/go-clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/ticket"
	"github.com/phemera-dev/phemera/session-gateway/internal/gateway"
)

func TestTicketCheckFailureNeverReachesTheWorker(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		err    error
		status int
	}{
		"invalid":     {ticket.ErrInvalid, http.StatusUnauthorized},
		"unavailable": {errors.New(testTicket), http.StatusServiceUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			var logs strings.Builder

			ctx := logging.NewContext(t.Context(), logging.New(&logs, slog.LevelDebug, logging.FormatText))
			checks := 0
			checker := checkerFunc(func(_ context.Context, value secret.String) error {
				checks++

				assert.Equal(t, testTicket, value.Reveal())

				return test.err
			})
			handler := gateway.New(rejectDial(t), clock.NewSystemClock(), checker)
			request := httptest.NewRequestWithContext(ctx, http.MethodConnect, "ignored:443", nil)
			request.Header.Set("Authorization", bearer)

			response := httptest.NewRecorder()

			// act
			handler.ServeHTTP(response, request)

			// assert
			assert.Equal(t, 1, checks)
			assert.Equal(t, test.status, response.Code)
			assert.NotContains(t, response.Body.String(), testTicket)
			assert.NotContains(t, logs.String(), testTicket)
		})
	}
}

func TestTicketIsCheckedBeforeDialingTheWorker(t *testing.T) {
	t.Parallel()

	// arrange
	checks := 0
	checker := checkerFunc(func(_ context.Context, value secret.String) error {
		assert.Equal(t, testTicket, value.Reveal())

		checks++

		return nil
	})
	dialed := false
	handler := gateway.New(func(context.Context) (net.Conn, error) {
		assert.Equal(t, 1, checks)

		dialed = true

		return nil, net.ErrClosed
	}, clock.NewSystemClock(), checker)
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.True(t, dialed)
	assert.Equal(t, 1, checks)
	assert.Equal(t, http.StatusBadGateway, response.Code)
}

func TestMissingTicketCheckerRefusesConnect(t *testing.T) {
	t.Parallel()

	// arrange
	handler := gateway.New(rejectDial(t), clock.NewSystemClock(), nil)
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Equal(t, http.StatusServiceUnavailable, response.Code)
}

func TestInvalidRequestsNeverReachTheAuthority(t *testing.T) {
	for name, test := range map[string]struct {
		method string
		header string
		body   string
		status int
	}{
		"non CONNECT":      {http.MethodGet, bearer, "", http.StatusNotFound},
		"missing ticket":   {http.MethodConnect, "", "", http.StatusUnauthorized},
		"malformed ticket": {http.MethodConnect, "Bearer a b", "", http.StatusUnauthorized},
		"not a UUID":       {http.MethodConnect, "Bearer invalid", "", http.StatusUnauthorized},
		"uppercase UUID":   {http.MethodConnect, "Bearer " + strings.ToUpper(testTicket), "", http.StatusUnauthorized},
		"compact UUID":     {http.MethodConnect, "Bearer " + strings.ReplaceAll(testTicket, "-", ""), "", http.StatusUnauthorized},
		"4096 bytes":       {http.MethodConnect, "Bearer " + strings.Repeat("x", maxTicketBytes), "", http.StatusUnauthorized},
		"body":             {http.MethodConnect, bearer, "body", http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			// arrange
			checks := 0
			checker := checkerFunc(func(context.Context, secret.String) error {
				checks++
				return ticket.ErrInvalid
			})
			handler := gateway.New(rejectDial(t), clock.NewSystemClock(), checker)

			request := httptest.NewRequest(test.method, "ignored:443", strings.NewReader(test.body))
			if test.header != "" {
				request.Header.Set("Authorization", test.header)
			}

			response := httptest.NewRecorder()

			// act
			handler.ServeHTTP(response, request)

			// assert
			assert.Zero(t, checks)
			assert.Equal(t, test.status, response.Code)
		})
	}
}

func TestTicketCheckHasABoundedDeadline(t *testing.T) {
	t.Parallel()

	// arrange
	var (
		checkCtx    context.Context
		deadline    time.Time
		hasDeadline bool
		remaining   time.Duration
	)

	checker := checkerFunc(func(ctx context.Context, _ secret.String) error {
		checkCtx = ctx
		deadline, hasDeadline = ctx.Deadline()
		remaining = time.Until(deadline)

		return ticket.ErrInvalid
	})
	handler := gateway.New(rejectDial(t), clock.NewSystemClock(), checker)
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	require.NotNil(t, checkCtx)
	require.True(t, hasDeadline)
	assert.Positive(t, remaining)
	assert.LessOrEqual(t, remaining, 5*time.Second)
	assert.ErrorIs(t, checkCtx.Err(), context.Canceled)
	assert.NoError(t, request.Context().Err())
	assert.Equal(t, http.StatusUnauthorized, response.Code)
}

func TestTicketCheckHonorsTheRequestDeadline(t *testing.T) {
	t.Parallel()

	// arrange
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	var (
		checkErr      error
		checkDeadline time.Time
	)

	checker := checkerFunc(func(ctx context.Context, _ secret.String) error {
		checkDeadline, _ = ctx.Deadline()
		select {
		case <-ctx.Done():
			checkErr = ctx.Err()
		case <-time.After(time.Second):
			t.Error("ticket check did not honor the request deadline")
		}

		return nil
	})
	handler := gateway.New(rejectDial(t), clock.NewSystemClock(), checker)
	request := httptest.NewRequestWithContext(ctx, http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	deadline, _ := ctx.Deadline()
	assert.Equal(t, deadline, checkDeadline)
	assert.ErrorIs(t, checkErr, context.DeadlineExceeded)
	assert.Equal(t, http.StatusServiceUnavailable, response.Code)
}

func TestTicketCheckIsCanceledWithTheRequest(t *testing.T) {
	t.Parallel()

	// arrange
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var checkErr error

	checker := checkerFunc(func(ctx context.Context, _ secret.String) error {
		cancel()

		checkErr = ctx.Err()

		return nil
	})
	handler := gateway.New(rejectDial(t), clock.NewSystemClock(), checker)
	request := httptest.NewRequestWithContext(ctx, http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.ErrorIs(t, checkErr, context.Canceled)
	assert.Equal(t, http.StatusServiceUnavailable, response.Code)
}
