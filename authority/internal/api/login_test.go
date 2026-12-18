package api

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/internal/secret"
)

func TestLoginServiceHandlerRefusesARequestOverTheLimit(t *testing.T) {
	t.Parallel()

	// arrange
	mux := http.NewServeMux()
	// The handler refuses the request before it reaches logins.
	mux.Handle(NewLoginServiceHandler(nil))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := authorityv1connect.NewLoginServiceClient(server.Client(), server.URL)
	request := connect.NewRequest(&authorityv1.LoginRequest{
		UserName: "alice",
		Password: strings.Repeat("a", maxLoginRequestBytes),
	})

	// act
	_, err := client.Login(t.Context(), request)

	// assert
	assert.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(err))
}

func TestLoginSignsInWithTheUserNameAndThePasswordOfTheRequest(t *testing.T) {
	t.Parallel()

	// arrange
	logins := &fakeLogins{token: secret.New("the-token")}
	handler := NewLoginService(logins)
	request := connect.NewRequest(&authorityv1.LoginRequest{UserName: "alice", Password: "correct horse battery staple"})

	// act
	_, err := handler.Login(t.Context(), request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, "alice", logins.userName)
	assert.Equal(t, "correct horse battery staple", logins.plaintext.Reveal())
}

func TestLoginReturnsTheTokenOfTheNewLoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewLoginService(&fakeLogins{token: secret.New("the-token")})
	request := connect.NewRequest(&authorityv1.LoginRequest{UserName: "alice", Password: "correct horse battery staple"})

	// act
	response, err := handler.Login(t.Context(), request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, "the-token", response.Msg.GetToken())
}

func TestLoginGivesAWrongPasswordAnUnknownUserAndAUserWithoutAPasswordTheSameError(t *testing.T) {
	t.Parallel()

	// arrange
	request := connect.NewRequest(&authorityv1.LoginRequest{UserName: "alice", Password: "correct horse battery staple"})
	login := func(reason string) error {
		handler := NewLoginService(&fakeLogins{err: fmt.Errorf("%w: %s", service.ErrWrongCredentials, reason)})

		_, err := handler.Login(t.Context(), request)

		return err
	}

	// act
	wrongPassword := login("wrong password")
	unknownUser := login("unknown user")
	noPassword := login("no local password")

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(wrongPassword))
	assert.Equal(t, wrongPassword, unknownUser)
	assert.Equal(t, wrongPassword, noPassword)
}

func TestLoginLogsAFailedLoginWithTheUserNameAndTheReasonWithoutThePassword(t *testing.T) {
	t.Parallel()

	// arrange
	var logs bytes.Buffer

	ctx := logging.NewContext(t.Context(), logging.New(&logs, slog.LevelInfo, logging.FormatText))
	handler := NewLoginService(&fakeLogins{err: fmt.Errorf("%w: unknown user", service.ErrWrongCredentials)})
	request := connect.NewRequest(&authorityv1.LoginRequest{UserName: "carol", Password: "correct horse battery staple"})

	// act
	_, err := handler.Login(ctx, request)

	// assert
	require.Error(t, err)
	assert.Contains(t, logs.String(), "login failed")
	assert.Contains(t, logs.String(), "user=carol")
	assert.Contains(t, logs.String(), "unknown user")
	assert.NotContains(t, logs.String(), "correct horse battery staple")
}

func TestLoginLogsALoginWhoseClientGaveUp(t *testing.T) {
	t.Parallel()

	// arrange
	var logs bytes.Buffer

	ctx := logging.NewContext(t.Context(), logging.New(&logs, slog.LevelInfo, logging.FormatText))
	handler := NewLoginService(&fakeLogins{err: context.Canceled})
	request := connect.NewRequest(&authorityv1.LoginRequest{UserName: "alice", Password: "correct horse battery staple"})

	// act
	_, err := handler.Login(ctx, request)

	// assert
	require.ErrorIs(t, err, context.Canceled)
	assert.Contains(t, logs.String(), "login failed")
	assert.Contains(t, logs.String(), "user=alice")
}

func TestLogoutRevokesTheLoginSessionOfTheCall(t *testing.T) {
	t.Parallel()

	// arrange
	ctx := signedInContext(t)
	loginSession, err := loginSessionFromContext(ctx)
	require.NoError(t, err)

	logins := &fakeLogins{}
	handler := NewLoginService(logins)

	// act
	_, err = handler.Logout(ctx, connect.NewRequest(&authorityv1.LogoutRequest{}))

	// assert
	require.NoError(t, err)
	assert.Equal(t, []model.LoginSession{loginSession}, logins.loggedOut)
	assert.False(t, logins.allLoginSessions)
}

func TestLogoutRevokesEveryLoginSessionOfTheUserWhenTheRequestAsksForIt(t *testing.T) {
	t.Parallel()

	// arrange
	logins := &fakeLogins{}
	handler := NewLoginService(logins)

	// act
	_, err := handler.Logout(signedInContext(t), connect.NewRequest(&authorityv1.LogoutRequest{AllSessions: true}))

	// assert
	require.NoError(t, err)
	assert.True(t, logins.allLoginSessions)
}

func TestLogoutFailsWithoutRevokingAnythingIfTheCallHasNoLoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	logins := &fakeLogins{}
	handler := NewLoginService(logins)

	// act
	_, err := handler.Logout(t.Context(), connect.NewRequest(&authorityv1.LogoutRequest{AllSessions: true}))

	// assert
	require.ErrorIs(t, err, errNoLoginSession)
	assert.Empty(t, logins.loggedOut)
}

type fakeLogins struct {
	token secret.String
	err   error

	userName         string
	plaintext        secret.String
	loggedOut        []model.LoginSession
	allLoginSessions bool
}

func (f *fakeLogins) Login(_ context.Context, userName string, plaintext secret.String) (secret.String, error) {
	f.userName = userName
	f.plaintext = plaintext

	return f.token, f.err
}

func (f *fakeLogins) Logout(_ context.Context, loginSession model.LoginSession, allLoginSessions bool) error {
	f.loggedOut = append(f.loggedOut, loginSession)
	f.allLoginSessions = allLoginSessions

	return f.err
}
