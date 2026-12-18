package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/internal/secret"
)

func TestLoginSessionInterceptorPutsTheLoginSessionIntoTheContext(t *testing.T) {
	t.Parallel()

	// arrange
	loginSession := model.LoginSession{
		ID:     model.LoginSessionID{1},
		UserID: model.UserID{2},
	}
	loginSessions := &fakeLoginSessions{byToken: map[string]model.LoginSession{"abc": loginSession}}
	found := make(chan model.LoginSession, 1)
	client := testClient(t, NewLoginSessionInterceptor(loginSessions), connect.UnaryInterceptorFunc(
		func(next connect.UnaryFunc) connect.UnaryFunc {
			return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				inContext, _ := loginSessionFromContext(ctx)
				found <- inContext

				return next(ctx, req)
			}
		},
	))

	// act
	_, err := client.CallUnary(t.Context(), requestWithToken("abc"))

	// assert
	require.NoError(t, err)
	assert.Equal(t, loginSession, <-found)
}

func TestLoginSessionInterceptorAddsTheUserAndTheLoginSessionToTheLogger(t *testing.T) {
	t.Parallel()

	// arrange
	var out bytes.Buffer

	loginSession := model.LoginSession{
		ID:     model.LoginSessionID{1},
		UserID: model.UserID{2},
	}
	loginSessions := &fakeLoginSessions{byToken: map[string]model.LoginSession{"abc": loginSession}}
	handler := NewLoginSessionInterceptor(loginSessions).WrapUnary(
		func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
			logging.FromContext(ctx).InfoContext(ctx, "handled")

			return connect.NewResponse(&emptypb.Empty{}), nil
		},
	)
	ctx := logging.NewContext(t.Context(), logging.New(&out, slog.LevelInfo, logging.FormatText))

	// act
	_, err := handler(ctx, requestWithToken("abc"))

	// assert
	require.NoError(t, err)
	assert.Contains(t, out.String(), "user_id="+loginSession.UserID.String())
	assert.Contains(t, out.String(), "session_id="+loginSession.ID.String())
}

func TestLoginSessionInterceptorRefusesACallWithoutAToken(t *testing.T) {
	t.Parallel()

	// arrange
	loginSessions := &fakeLoginSessions{}
	client := testClient(t, NewLoginSessionInterceptor(loginSessions))

	// act
	_, err := client.CallUnary(t.Context(), connect.NewRequest(&emptypb.Empty{}))

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	assert.False(t, loginSessions.called.Load())
}

func TestLoginSessionInterceptorRefusesAnUnknownTokenWithoutTheReason(t *testing.T) {
	t.Parallel()

	// arrange
	client := testClient(t, NewLoginSessionInterceptor(&fakeLoginSessions{}))

	// act
	_, err := client.CallUnary(t.Context(), requestWithToken("unknown"))

	// assert
	var connectErr *connect.Error

	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, connect.CodeUnauthenticated, connectErr.Code())
	assert.Equal(t, "not signed in", connectErr.Message())
}

func TestLoginSessionInterceptorDoesNotReportAFailedLookupAsNotSignedIn(t *testing.T) {
	t.Parallel()

	// arrange
	client := testClient(t, NewLoginSessionInterceptor(&fakeLoginSessions{err: errors.New("connection refused")}))

	// act
	_, err := client.CallUnary(t.Context(), requestWithToken("abc"))

	// assert
	assert.Equal(t, connect.CodeUnknown, connect.CodeOf(err))
}

func TestLoginSessionInterceptorLetsAPublicProcedureThroughWithoutAToken(t *testing.T) {
	t.Parallel()

	// arrange
	loginSessions := &fakeLoginSessions{}
	client := testClient(t, NewLoginSessionInterceptor(loginSessions, testProcedure))

	// act
	_, err := client.CallUnary(t.Context(), connect.NewRequest(&emptypb.Empty{}))

	// assert
	require.NoError(t, err)
	assert.False(t, loginSessions.called.Load())
}

func TestLoginSessionInterceptorRefusesAStreamWithoutAToken(t *testing.T) {
	t.Parallel()

	// arrange
	reached := false
	handler := NewLoginSessionInterceptor(&fakeLoginSessions{}).WrapStreamingHandler(
		func(context.Context, connect.StreamingHandlerConn) error {
			reached = true

			return nil
		},
	)

	// act
	err := handler(t.Context(), streamWithoutToken{})

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	assert.False(t, reached)
}

func TestBearerTokenReadsTheAuthorizationHeader(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		header string
		token  string
		ok     bool
	}{
		"bearer token":    {"Bearer abc", "abc", true},
		"any letter case": {"bEaReR abc", "abc", true},
		"no header":       {"", "", false},
		"another scheme":  {"Basic YWxpY2U6c2VjcmV0", "", false},
		"no token":        {"Bearer ", "", false},
		"only a scheme":   {"Bearer", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			header := http.Header{}
			if test.header != "" {
				header.Set("Authorization", test.header)
			}

			// act
			token, ok := bearerToken(header)

			// assert
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.token, token.Reveal())
		})
	}
}

type fakeLoginSessions struct {
	byToken map[string]model.LoginSession
	err     error
	called  atomic.Bool
}

func (f *fakeLoginSessions) FindByToken(_ context.Context, token secret.String) (model.LoginSession, error) {
	f.called.Store(true)

	if f.err != nil {
		return model.LoginSession{}, f.err
	}

	loginSession, ok := f.byToken[token.Reveal()]
	if !ok {
		return model.LoginSession{}, fmt.Errorf("%w: unknown or expired token", service.ErrNotSignedIn)
	}

	return loginSession, nil
}

type streamWithoutToken struct {
	connect.StreamingHandlerConn
}

func (streamWithoutToken) Spec() connect.Spec {
	return connect.Spec{Procedure: "/phemera.authority.v1.SomeService/Stream"}
}

func (streamWithoutToken) RequestHeader() http.Header {
	return http.Header{}
}

// testProcedure is a unary procedure that the tests serve themselves, so they
// don't depend on a procedure of the API.
const testProcedure = "/phemera.authority.v1.TestService/Call"

func testClient(t *testing.T, interceptors ...connect.Interceptor) *connect.Client[emptypb.Empty, emptypb.Empty] {
	t.Helper()

	mux := http.NewServeMux()
	mux.Handle(testProcedure, connect.NewUnaryHandler(
		testProcedure,
		func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
			return connect.NewResponse(&emptypb.Empty{}), nil
		},
		connect.WithInterceptors(interceptors...),
	))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return connect.NewClient[emptypb.Empty, emptypb.Empty](server.Client(), server.URL+testProcedure)
}

func requestWithToken(token string) *connect.Request[emptypb.Empty] {
	request := connect.NewRequest(&emptypb.Empty{})
	request.Header().Set("Authorization", "Bearer "+token)

	return request
}

func signedInContext(t *testing.T) context.Context {
	t.Helper()

	loginSession := model.LoginSession{ID: model.LoginSessionID{1}, UserID: model.UserID{2}}

	return context.WithValue(t.Context(), loginSessionKey{}, loginSession)
}
