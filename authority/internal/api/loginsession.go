package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/internal/secret"
)

// LoginSessionLookup finds the login session that a session token belongs to.
type LoginSessionLookup interface {
	FindByToken(ctx context.Context, token secret.String) (model.LoginSession, error)
}

// NewLoginSessionInterceptor returns an interceptor that requires a session
// token. It puts the login session of the token into the call's context. A
// procedure in public needs no token.
func NewLoginSessionInterceptor(loginSessions LoginSessionLookup, public ...string) connect.Interceptor {
	return loginSessionInterceptor{loginSessions: loginSessions, public: public}
}

type loginSessionInterceptor struct {
	loginSessions LoginSessionLookup
	public        []string
}

func (i loginSessionInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		ctx, err := i.withLoginSession(ctx, req.Spec(), req.Header())
		if err != nil {
			return nil, err
		}

		return next(ctx, req)
	}
}

func (loginSessionInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i loginSessionInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		ctx, err := i.withLoginSession(ctx, conn.Spec(), conn.RequestHeader())
		if err != nil {
			return err
		}

		return next(ctx, conn)
	}
}

func (i loginSessionInterceptor) withLoginSession(ctx context.Context, spec connect.Spec, header http.Header) (context.Context, error) {
	if slices.Contains(i.public, spec.Procedure) {
		return ctx, nil
	}

	token, ok := bearerToken(header)
	if !ok {
		return ctx, clientError(service.ErrNotSignedIn)
	}

	loginSession, err := i.loginSessions.FindByToken(ctx, token)
	if err != nil {
		return ctx, clientError(err)
	}

	logger := logging.FromContext(ctx).With("user_id", loginSession.UserID.String(), "session_id", loginSession.ID.String())

	return context.WithValue(logging.NewContext(ctx, logger), loginSessionKey{}, loginSession), nil
}

// bearerToken returns the token from an `Authorization: Bearer` header. HTTP
// compares auth schemes without regard to case.
func bearerToken(header http.Header) (secret.String, bool) {
	scheme, token, found := strings.Cut(header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return secret.String{}, false
	}

	return secret.New(token), true
}

type loginSessionKey struct{}

var errNoLoginSession = errors.New("the call has no session")

func loginSessionFromContext(ctx context.Context) (model.LoginSession, error) {
	loginSession, ok := ctx.Value(loginSessionKey{}).(model.LoginSession)
	if !ok {
		return model.LoginSession{}, errNoLoginSession
	}

	return loginSession, nil
}

func signedInUserIDFromContext(ctx context.Context) (model.UserID, error) {
	loginSession, err := loginSessionFromContext(ctx)
	if err != nil {
		return model.UserID{}, err
	}

	return loginSession.UserID, nil
}
