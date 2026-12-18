package command

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/cli/internal/connections"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
)

// fakeLoginService stands in for an authority. It gives out the session token
// "new token" and records which sessions are ended.
type fakeLoginService struct {
	authorityv1connect.UnimplementedLoginServiceHandler

	refuseToEndSessions bool

	mutex               sync.Mutex
	endedAuthorizations []string
}

func (service *fakeLoginService) Login(
	context.Context, *connect.Request[authorityv1.LoginRequest],
) (*connect.Response[authorityv1.LoginResponse], error) {
	return connect.NewResponse(&authorityv1.LoginResponse{Token: "new token"}), nil
}

func (service *fakeLoginService) Logout(
	_ context.Context, request *connect.Request[authorityv1.LogoutRequest],
) (*connect.Response[authorityv1.LogoutResponse], error) {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	if service.refuseToEndSessions {
		return nil, connect.NewError(connect.CodeInternal, errors.New("the database is down"))
	}

	service.endedAuthorizations = append(service.endedAuthorizations, request.Header().Get("Authorization"))

	return connect.NewResponse(&authorityv1.LogoutResponse{}), nil
}

func (service *fakeLoginService) authorizationsOfEndedSessions() []string {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	return service.endedAuthorizations
}

// storeThatCannotSave stands in for the saved connections. It names a new
// connection after its URL and fails every Save.
type storeThatCannotSave struct {
	connections.Store
}

func (storeThatCannotSave) ForLogin(authorityURL, _ string) (connections.Connection, error) {
	return connections.Connection{Name: authorityURL, AuthorityURL: authorityURL}, nil
}

func (storeThatCannotSave) Save(connections.Connection) (connections.Connection, error) {
	return connections.Connection{}, errors.New("the disk is full")
}

// startAuthority starts an authority that serves only service, and returns
// its URL.
func startAuthority(t *testing.T, service *fakeLoginService) string {
	t.Helper()

	handlers := http.NewServeMux()
	handlers.Handle(authorityv1connect.NewLoginServiceHandler(service))

	authority := httptest.NewServer(handlers)
	t.Cleanup(authority.Close)

	return authority.URL
}

// runPhemera runs phemera with arguments on the saved connections in store,
// and returns what the command wrote to stdout. A command that signs in reads
// the user name "alice" and the password "hunter2".
func runPhemera(t *testing.T, store connections.Store, arguments ...string) (string, error) {
	t.Helper()

	var stdout bytes.Buffer

	phemera := New(store)
	phemera.Reader = strings.NewReader("alice\nhunter2\n")
	phemera.Writer = &stdout
	phemera.ErrWriter = io.Discard

	err := phemera.Run(t.Context(), append([]string{"phemera"}, arguments...))

	return stdout.String(), err
}

// loginWhenSavingFails runs phemera login against service, with saved
// connections that can't be written.
func loginWhenSavingFails(t *testing.T, service *fakeLoginService) error {
	t.Helper()

	_, err := runPhemera(t, storeThatCannotSave{}, "login", startAuthority(t, service))

	return err
}

func TestLoginEndsTheNewSessionWhenItCannotSaveIt(t *testing.T) {
	t.Parallel()

	// arrange
	service := &fakeLoginService{}

	// act
	err := loginWhenSavingFails(t, service)

	// assert
	require.Error(t, err)
	assert.Equal(t, []string{"Bearer new token"}, service.authorizationsOfEndedSessions())
}

func TestLoginSaysWhenItCanNeitherSaveNorEndTheNewSession(t *testing.T) {
	t.Parallel()

	// arrange
	service := &fakeLoginService{refuseToEndSessions: true}

	// act
	err := loginWhenSavingFails(t, service)

	// assert
	require.Error(t, err)
	assert.Contains(t, Message(err), "stays valid until it expires")
}

func TestLoginSavesAConnectionThatConnectionsListShows(t *testing.T) {
	// arrange
	configDirectory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDirectory)
	// macOS takes the configuration directory from HOME.
	t.Setenv("HOME", configDirectory)
	// Windows takes the configuration directory from AppData.
	t.Setenv("AppData", configDirectory)

	store := connections.NewStore()
	authorityURL := startAuthority(t, &fakeLoginService{})

	// act
	_, err := runPhemera(t, store, "--connection", "production", "login", authorityURL)

	// assert
	require.NoError(t, err)

	listed, err := runPhemera(t, store, "--output", "json", "connections", "list")
	require.NoError(t, err)
	assert.JSONEq(t, `{"connections": [{"name": "production", "server": "`+authorityURL+`", "tokenSaved": true}]}`, listed)
}
