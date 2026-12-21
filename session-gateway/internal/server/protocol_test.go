package server_test

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/session-gateway/internal/server"
)

func TestServerNegotiatesHTTP1(t *testing.T) {
	// arrange
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()

	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := server.New(t.Context(), "invalid", &tls.Config{
		Certificates: fixture.TLS.Certificates,
	}, nil)
	defer func() { _ = srv.Close() }()

	served := make(chan error, 1)
	go func() {
		served <- srv.ServeTLS(listener, "", "")
	}()

	dialer := &net.Dialer{Timeout: 5 * time.Second}

	// act
	client, err := tls.DialWithDialer(dialer, "tcp", listener.Addr().String(), &tls.Config{
		RootCAs:    roots,
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1"},
	})
	require.NoError(t, err)

	defer func() { _ = client.Close() }()

	// assert
	require.Equal(t, "http/1.1", client.ConnectionState().NegotiatedProtocol)
	require.NoError(t, srv.Close())
	require.ErrorIs(t, <-served, http.ErrServerClosed)
}
