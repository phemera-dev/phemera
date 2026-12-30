package sshsession

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/secret"
)

func testGateway(t *testing.T, handler http.HandlerFunc) (string, *tls.Config) {
	t.Helper()

	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	return server.Listener.Addr().String(), &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
}

const connectOK = "HTTP/1.1 200 Connection Established\r\n\r\n"

func testRawGateway(t *testing.T, response string) (string, *tls.Config) {
	t.Helper()

	return testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}

		defer func() { _ = conn.Close() }()

		// Rejected responses may cause the client to close while the server writes.
		_, _ = io.WriteString(conn, response)
	})
}

func TestGatewaySendsConnectRequest(t *testing.T) {
	requests := make(chan *http.Request, 1)

	address, config := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		requests <- r

		w.WriteHeader(http.StatusOK)
	})

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	select {
	case request := <-requests:
		assert.Equal(t, http.MethodConnect, request.Method)
		assert.Equal(t, 1, request.ProtoMajor)
		assert.Equal(t, address, request.Host)
		assert.Equal(t, "Bearer "+ticketID, request.Header.Get("Authorization"))
		assert.EqualValues(t, 0, request.ContentLength)
	case <-time.After(5 * time.Second):
		t.Fatal("CONNECT did not reach gateway")
	}
}

func TestGatewayPreservesBufferedSSHBytes(t *testing.T) {
	const banner = "SSH-2.0-test\r\n"

	address, config := testRawGateway(t, connectOK+banner)

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))

	var got [len(banner)]byte

	_, err = io.ReadFull(conn, got[:])
	require.NoError(t, err)
	assert.Equal(t, banner, string(got[:]))
}

func TestGatewayRelaysStreamsLargerThanHeaderLimit(t *testing.T) {
	const streamSize = 128 * 1024

	stream := strings.Repeat("x", streamSize)

	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}

		defer func() { _ = conn.Close() }()

		if !assert.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second))) {
			return
		}

		if _, err := io.WriteString(conn, connectOK); !assert.NoError(t, err) {
			return
		}

		var request [4]byte

		if _, err := io.ReadFull(conn, request[:]); !assert.NoError(t, err) {
			return
		}

		assert.Equal(t, "ping", string(request[:]))

		_, err = io.WriteString(conn, "pong"+stream)
		assert.NoError(t, err)
	})

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	_, err = io.WriteString(conn, "ping")
	require.NoError(t, err)

	var got [streamSize + len("pong")]byte

	_, err = io.ReadFull(conn, got[:])
	require.NoError(t, err)
	assert.Equal(t, "pong"+stream, string(got[:]))
}

func TestGatewayRejectsHTTPError(t *testing.T) {
	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, ticketID)
	})

	assertGatewayFailure(t, address, config, "401")
}

func TestGatewayRejectsUntrustedCertificate(t *testing.T) {
	address, _ := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("ticket sent before TLS verification")
		w.WriteHeader(http.StatusOK)
	})

	assertGatewayFailure(t, address, &tls.Config{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS12}, "certificate")
}

func TestGatewayRejectsWrongHostname(t *testing.T) {
	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("ticket sent before hostname verification")
		w.WriteHeader(http.StatusOK)
	})
	config.ServerName = "wrong.invalid"

	assertGatewayFailure(t, address, config, "certificate")
}

func TestGatewayStopsWhenContextIsCanceled(t *testing.T) {
	entered := make(chan struct{})

	address, config := testGateway(t, func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		conn, err := dialGateway(ctx, address, secret.New(ticketID), config)
		if conn != nil {
			_ = conn.Close()
		}

		done <- err
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("CONNECT did not reach gateway")
	}

	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
		assert.ErrorContains(t, err, address)
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not interrupt CONNECT")
	}
}

func TestGatewayStopsWhenContextDeadlineExpires(t *testing.T) {
	address, config := testGateway(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	conn, err := dialGateway(ctx, address, secret.New(ticketID), config)
	if conn != nil {
		_ = conn.Close()
	}

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, conn)
	assert.ErrorContains(t, err, address)
}

func TestGatewayStopsWhenEstablishmentTimeoutExpires(t *testing.T) {
	address, config := testGateway(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The watchdog cancels rather than expires so it cannot satisfy the assertion.
	watchdog := time.AfterFunc(5*time.Second, cancel)
	defer watchdog.Stop()

	conn, err := establishGateway(ctx, address, secret.New(ticketID), config, time.Second)
	if conn != nil {
		_ = conn.Close()
	}

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, conn)
	assert.NoError(t, ctx.Err())
}

func TestGatewayConnectionRemainsUsableAfterEstablishmentTimeout(t *testing.T) {
	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}

		defer func() { _ = conn.Close() }()

		if !assert.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second))) {
			return
		}

		if _, err := io.WriteString(conn, connectOK); !assert.NoError(t, err) {
			return
		}

		var request [4]byte

		if _, err := io.ReadFull(conn, request[:]); !assert.NoError(t, err) {
			return
		}

		_, err = conn.Write(request[:])
		assert.NoError(t, err)
	})

	const timeout = time.Second

	conn, err := establishGateway(context.Background(), address, secret.New(ticketID), config, timeout)
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	watchdog := time.AfterFunc(5*time.Second, func() { _ = conn.Close() })
	defer watchdog.Stop()

	time.Sleep(timeout)

	_, err = io.WriteString(conn, "ping")
	require.NoError(t, err)

	var got [4]byte

	_, err = io.ReadFull(conn, got[:])
	require.NoError(t, err)
	assert.Equal(t, "ping", string(got[:]))
}

func TestGatewayUnavailable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), &tls.Config{MinVersion: tls.VersionTLS12})
	if conn != nil {
		_ = conn.Close()
	}

	require.Error(t, err)
	assert.Nil(t, conn)
	assert.ErrorContains(t, err, address)
}

func TestGatewayRejectsMalformedResponseWithoutLeakingTicket(t *testing.T) {
	address, config := testRawGateway(t, "not HTTP "+ticketID+"\r\n\r\n")
	assertGatewayFailure(t, address, config, "reading the CONNECT response failed")
}

func TestGatewayRejectsOversizedResponseWithoutLeakingTicket(t *testing.T) {
	response := "HTTP/1.1 200 Connection Established\r\nX-Large: " + strings.Repeat("x", 64<<10) + "\r\nX-Ticket: " + ticketID + "\r\n\r\n"
	address, config := testRawGateway(t, response)
	assertGatewayFailure(t, address, config, "reading the CONNECT response failed")
}

func TestGatewayAcceptsInformationalResponses(t *testing.T) {
	const banner = "SSH-2.0-test\r\n"

	address, config := testRawGateway(t, "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 103 Early Hints\r\n\r\n"+connectOK+banner)

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))

	var got [len(banner)]byte

	_, err = io.ReadFull(conn, got[:])
	require.NoError(t, err)
	assert.Equal(t, banner, string(got[:]))
}

func TestGatewayLimitsCumulativeResponseHeaderBytes(t *testing.T) {
	response := strings.Repeat("HTTP/1.1 103 Early Hints\r\nX-Large: "+strings.Repeat("x", 24<<10)+"\r\n\r\n", 3) + connectOK
	address, config := testRawGateway(t, response)
	assertGatewayFailure(t, address, config, "reading the CONNECT response failed")
}

func TestGatewayRejectsSwitchingProtocols(t *testing.T) {
	address, config := testRawGateway(t, "HTTP/1.1 101 Switching Protocols\r\n\r\n"+connectOK)
	assertGatewayFailure(t, address, config, "101")
}

func TestGatewayRejectsInvalidAddress(t *testing.T) {
	assertGatewayFailure(t, "gateway.example:0", &tls.Config{MinVersion: tls.VersionTLS12}, "want a valid port")
}

func assertGatewayFailure(t *testing.T, address string, config *tls.Config, wantError string) {
	t.Helper()

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
	if conn != nil {
		_ = conn.Close()
	}

	require.Error(t, err)
	assert.Nil(t, conn)
	assert.ErrorContains(t, err, address)
	assert.ErrorContains(t, err, wantError)
	assert.NotContains(t, err.Error(), ticketID)
}
