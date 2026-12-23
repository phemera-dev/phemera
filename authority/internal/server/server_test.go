package server

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/config"
	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1/authorityinternalv1connect"
	"github.com/phemera-dev/phemera/internal/certreload"
	"github.com/phemera-dev/phemera/internal/systemd/systemdtest"
)

const unreachableDatabaseURL = "postgres://phemera@127.0.0.1:1/phemera?sslmode=disable"

func TestRunStopsAtAMissingExternalCertificateBeforeTheDatabase(t *testing.T) {
	t.Parallel()

	// arrange
	_, keyFile := writeKeyPair(t)
	missing := filepath.Join(t.TempDir(), "tls.crt")
	cfg := config.Config{
		ExternalAPI: config.ExternalAPI{TLS: config.ExternalTLS{CertFile: missing, KeyFile: keyFile}},
		Database:    config.Database{URL: unreachableDatabaseURL},
	}

	// act
	err := run(t.Context(), cfg, time.Second)

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), missing)
	assert.NotContains(t, err.Error(), "database")
}

func TestRunStopsAtAMissingInternalCertificateBeforeTheDatabase(t *testing.T) {
	t.Parallel()

	// arrange
	_, keyFile := writeKeyPair(t)
	missing := filepath.Join(t.TempDir(), "tls.crt")
	cfg := config.Config{
		ExternalAPI: config.ExternalAPI{TLS: config.ExternalTLS{Disabled: true}},
		InternalAPI: config.InternalAPI{TLS: config.InternalTLS{CertFile: missing, KeyFile: keyFile}},
		Database:    config.Database{URL: unreachableDatabaseURL},
	}

	// act
	err := run(t.Context(), cfg, time.Second)

	// assert
	require.Error(t, err)
	assert.Contains(t, err.Error(), missing)
	assert.NotContains(t, err.Error(), "database")
}

func TestRunWarnsWhenTLSIsDisabledForTheExternalAPI(t *testing.T) {
	// The warning goes to the default logger, which is global.

	// arrange
	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	certFile, keyFile := writeKeyPair(t)
	cfg := config.Config{
		ExternalAPI: config.ExternalAPI{TLS: config.ExternalTLS{Disabled: true}},
		InternalAPI: config.InternalAPI{TLS: config.InternalTLS{CertFile: certFile, KeyFile: keyFile}},
		Database:    config.Database{URL: unreachableDatabaseURL},
	}

	// run would wait for the unreachable database.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// act
	_ = run(ctx, cfg, time.Second)

	// assert
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "the external API serves plain HTTP")
}

func TestRunWarnsWhenWorkloadAuthenticationIsBypassed(t *testing.T) {
	// The warning goes to the default logger, which is global.

	// arrange
	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	certFile, keyFile := writeKeyPair(t)
	cfg := config.Config{
		ExternalAPI: config.ExternalAPI{TLS: config.ExternalTLS{Disabled: true}},
		InternalAPI: config.InternalAPI{
			TLS:                     config.InternalTLS{CertFile: certFile, KeyFile: keyFile},
			DevAllowUnauthenticated: true,
		},
		Database: config.Database{URL: unreachableDatabaseURL},
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// act
	_ = run(ctx, cfg, time.Second)

	// assert
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "the internal API accepts unauthenticated calls")
	assert.Contains(t, logs.String(), "PHEMERA_AUTHORITY__INTERNAL_API__DEV_ALLOW_UNAUTHENTICATED")
}

func TestRunIsNotReadyWhileItWaitsForTheDatabase(t *testing.T) {
	// systemdtest.Listen sets NOTIFY_SOCKET, which is global.

	// arrange
	socket := systemdtest.Listen(t)
	certFile, keyFile := writeKeyPair(t)
	cfg := config.Config{
		ExternalAPI: config.ExternalAPI{TLS: config.ExternalTLS{Disabled: true}},
		InternalAPI: config.InternalAPI{TLS: config.InternalTLS{CertFile: certFile, KeyFile: keyFile}},
		Database:    config.Database{URL: unreachableDatabaseURL},
	}

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	// act
	err := run(ctx, cfg, time.Second)

	// assert
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "stopped waiting for the database")
	require.NoError(t, socket.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
	_, _, err = socket.ReadFrom(make([]byte, 64))
	assert.ErrorIs(t, err, os.ErrDeadlineExceeded, "run told systemd something")
}

func TestNewAuthorityServersGivesEachServerTheListenAddressFromItsPartOfTheConfig(t *testing.T) {
	t.Parallel()

	// arrange
	// A pool connects to the database only when a query needs it.
	pool, err := pgxpool.New(t.Context(), unreachableDatabaseURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	certFile, keyFile := writeKeyPair(t)
	internalCertificate, err := certreload.Load(certFile, keyFile)
	require.NoError(t, err)

	cfg := config.Config{
		ExternalAPI: config.ExternalAPI{ListenAddress: "external.example:1"},
		InternalAPI: config.InternalAPI{ListenAddress: "internal.example:2"},
		Metrics:     config.Metrics{ListenAddress: "metrics.example:3"},
	}

	// act
	servers, err := newAuthorityServers(cfg, pool, nil, internalCertificate, http.NotFoundHandler())

	// assert
	require.NoError(t, err)
	assert.Equal(t, "external.example:1", servers.externalAPI.Addr)
	assert.Equal(t, "internal.example:2", servers.internalAPI.Addr)
	assert.Equal(t, "metrics.example:3", servers.metrics.Addr)
}

func TestNewAuthorityServersRequiresWorkloadAuthenticationUnlessDevelopmentBypassIsEnabled(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		devAllowUnauthenticated bool
		want                    connect.Code
	}{
		"default":     {want: connect.CodeUnauthenticated},
		"development": {devAllowUnauthenticated: true, want: connect.CodeInvalidArgument},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			pool, err := pgxpool.New(t.Context(), unreachableDatabaseURL)
			require.NoError(t, err)
			t.Cleanup(pool.Close)

			certFile, keyFile := writeKeyPair(t)
			certificate, err := certreload.Load(certFile, keyFile)
			require.NoError(t, err)

			cfg := config.Config{InternalAPI: config.InternalAPI{DevAllowUnauthenticated: tt.devAllowUnauthenticated}}
			servers, err := newAuthorityServers(cfg, pool, nil, certificate, http.NotFoundHandler())
			require.NoError(t, err)

			server := httptest.NewTLSServer(servers.internalAPI.Handler)
			t.Cleanup(server.Close)

			client := authorityinternalv1connect.NewWorkerSessionServiceClient(server.Client(), server.URL)

			// act and assert: invalid requests reach validation only with the bypass.
			_, err = client.PrepareSession(t.Context(), connect.NewRequest(&authorityinternalv1.PrepareSessionRequest{}))
			assert.Equal(t, tt.want, connect.CodeOf(err))

			_, err = client.IssueSessionCredential(t.Context(), connect.NewRequest(&authorityinternalv1.IssueSessionCredentialRequest{}))
			assert.Equal(t, tt.want, connect.CodeOf(err))

			validation := authorityinternalv1connect.NewTicketValidationServiceClient(server.Client(), server.URL)
			_, err = validation.CheckTicket(t.Context(), connect.NewRequest(&authorityinternalv1.CheckTicketRequest{}))
			assert.Equal(t, tt.want, connect.CodeOf(err))
		})
	}
}
