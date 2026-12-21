package gateway_test

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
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

// The wire limit includes the version, space and newline.
const maxTicketBytes = 4096 - len("phemera-session-v1 ") - 1

const (
	testTicket = "MiXeD-private-test-ticket"
	bearer     = "Bearer " + testTicket
)

type checkerFunc func(context.Context, secret.String) error

func (f checkerFunc) Check(ctx context.Context, admissionTicket secret.String) error {
	return f(ctx, admissionTicket)
}

func newHandler(dial gateway.DialWorker) http.Handler {
	return gateway.New(dial, clock.NewSystemClock(), checkerFunc(func(context.Context, secret.String) error { return nil }))
}

func rejectDial(t *testing.T) gateway.DialWorker {
	t.Helper()

	return func(context.Context) (net.Conn, error) {
		t.Error("unexpected connection to worker")

		return nil, net.ErrClosed
	}
}

func TestUnauthorized(t *testing.T) {
	for name, headers := range map[string][]string{
		"missing":      nil,
		"wrong scheme": {"Basic ticket"},
		"empty":        {"Bearer "},
		"space":        {"Bearer a b"},
		"tab":          {"Bearer\tticket"},
		"duplicate":    {bearer, "Bearer other"},
		"too long":     {"Bearer " + strings.Repeat("x", maxTicketBytes+1)},
	} {
		t.Run(name, func(t *testing.T) {
			// arrange
			handler := newHandler(rejectDial(t))
			request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)

			for _, header := range headers {
				request.Header.Add("Authorization", header)
			}

			response := httptest.NewRecorder()

			// act
			handler.ServeHTTP(response, request)

			// assert
			assert.Equal(t, http.StatusUnauthorized, response.Code)
			assert.Equal(t, "Bearer", response.Header().Get("WWW-Authenticate"))
		})
	}
}

func TestNonConnect(t *testing.T) {
	// arrange
	handler := newHandler(rejectDial(t))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Equal(t, http.StatusNotFound, response.Code)
}

func TestConnectWithBody(t *testing.T) {
	// arrange
	handler := newHandler(rejectDial(t))
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", strings.NewReader("body"))
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func failedDial(context.Context) (net.Conn, error) {
	return nil, net.ErrClosed
}

func TestDialFailure(t *testing.T) {
	// arrange
	handler := newHandler(failedDial)
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Equal(t, http.StatusBadGateway, response.Code)
}

func TestDialFailureLogOmitsTicket(t *testing.T) {
	// arrange
	var logs strings.Builder

	logger := logging.New(&logs, slog.LevelError, logging.FormatText)
	ctx := logging.NewContext(t.Context(), logger)
	handler := newHandler(failedDial)

	request := httptest.NewRequestWithContext(ctx, http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Contains(t, logs.String(), "dialing ssh-proxy")
	assert.NotContains(t, logs.String(), testTicket)
}

func TestForwardedTicket(t *testing.T) {
	for name, test := range map[string]struct {
		scheme string
		ticket string
	}{
		"lowercase":    {"bearer ", testTicket},
		"extra spaces": {"Bearer  ", testTicket},
		"4096 bytes":   {"Bearer ", strings.Repeat("x", maxTicketBytes)},
	} {
		t.Run(name, func(t *testing.T) {
			// arrange
			session := newTunnel(t)

			// act
			worker := session.connect(t, test.scheme+test.ticket, "")

			// assert
			line, err := bufio.NewReader(worker).ReadString('\n')
			require.NoError(t, err)
			assert.Equal(t, "phemera-session-v1 "+test.ticket+"\n", line)
		})
	}
}

func TestBufferedClientData(t *testing.T) {
	// arrange
	session := newTunnel(t)

	// act
	worker := session.connect(t, bearer, "hello")

	// assert
	const want = "phemera-session-v1 " + testTicket + "\nhello"

	var got [len(want)]byte

	_, err := io.ReadFull(worker, got[:])
	require.NoError(t, err)
	assert.Equal(t, want, string(got[:]))
}

func TestWorkerGreeting(t *testing.T) {
	// arrange
	session := newTunnel(t)
	worker := session.connect(t, bearer, "")

	// act
	_, err := io.WriteString(worker, "SSH-2.0-worker\r\n")
	require.NoError(t, err)

	// assert
	line, err := session.reader.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "SSH-2.0-worker\r\n", line)
}

func TestTunnelShutdown(t *testing.T) {
	for _, event := range []string{"client EOF", "worker EOF", "shutdown"} {
		t.Run(event, func(t *testing.T) {
			// arrange
			session := newTunnel(t)
			worker := session.connect(t, bearer, "")

			reader := bufio.NewReader(worker)
			_, err := reader.ReadString('\n')
			require.NoError(t, err)

			// act
			switch event {
			case "client EOF":
				require.NoError(t, session.client.CloseWrite())
			case "worker EOF":
				require.NoError(t, worker.CloseWrite())
			case "shutdown":
				session.cancel()
			}

			// assert
			_, err = reader.ReadByte()
			require.ErrorIs(t, err, io.EOF)

			_, err = session.reader.ReadByte()
			require.ErrorIs(t, err, io.EOF)
		})
	}
}

func TestClosedWorkerRejectsPreamble(t *testing.T) {
	// arrange
	worker, peer := net.Pipe()
	require.NoError(t, peer.Close())

	handler := newHandler(func(context.Context) (net.Conn, error) {
		return worker, nil
	})

	request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Equal(t, http.StatusBadGateway, response.Code)
}

func TestHijackFailure(t *testing.T) {
	// arrange
	worker, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() { _ = worker.Close() }()

	handler := newHandler(gateway.TCPWorker(worker.Addr().String()))
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := httptest.NewRecorder()

	// act
	handler.ServeHTTP(response, request)

	// assert
	assert.Equal(t, http.StatusInternalServerError, response.Code)
}

type tunnel struct {
	client   *tls.Conn
	reader   *bufio.Reader
	listener *net.TCPListener
	cancel   context.CancelFunc
}

func newTunnel(t *testing.T) *tunnel {
	t.Helper()

	return newTunnelWithChecker(t, checkerFunc(func(context.Context, secret.String) error { return nil }))
}

func newTunnelWithChecker(t *testing.T, checker ticket.Checker) *tunnel {
	t.Helper()

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)

	t.Cleanup(func() { _ = listener.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	server := httptest.NewUnstartedServer(gateway.New(gateway.TCPWorker(listener.Addr().String()), clock.NewSystemClock(), checker))
	server.Config.BaseContext = func(net.Listener) context.Context { return ctx }

	server.StartTLS()
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	dialer := &net.Dialer{Timeout: 5 * time.Second}

	client, err := tls.DialWithDialer(dialer, "tcp", server.Listener.Addr().String(), &tls.Config{
		RootCAs:    roots,
		MinVersion: tls.VersionTLS12,
	})
	require.NoError(t, err)

	t.Cleanup(func() { _ = client.Close() })

	deadline := time.Now().Add(5 * time.Second)
	require.NoError(t, client.SetDeadline(deadline))
	require.NoError(t, listener.SetDeadline(deadline))

	return &tunnel{client: client, reader: bufio.NewReader(client), listener: listener, cancel: cancel}
}

func (s *tunnel) connect(t *testing.T, auth, payload string) *net.TCPConn {
	t.Helper()

	const start = "CONNECT ignored:443 HTTP/1.1\r\nHost: ignored:443\r\nAuthorization: "

	_, err := io.WriteString(s.client, start+auth+"\r\n\r\n"+payload)
	require.NoError(t, err)

	response, err := http.ReadResponse(s.reader, &http.Request{Method: http.MethodConnect})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)

	worker, err := s.listener.AcceptTCP()
	require.NoError(t, err)

	t.Cleanup(func() { _ = worker.Close() })

	require.NoError(t, worker.SetDeadline(time.Now().Add(5*time.Second)))

	return worker
}

type hijacker struct {
	*httptest.ResponseRecorder
	client net.Conn
}

func (h hijacker) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	buffer := bufio.NewReadWriter(bufio.NewReader(h.client), bufio.NewWriter(h.client))

	return h.client, buffer, nil
}

func TestCancellationUnblocksStalledWorker(t *testing.T) {
	// arrange
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	client, peer := net.Pipe()
	defer func() { _ = peer.Close() }()

	worker, upstream := net.Pipe()
	defer func() { _ = upstream.Close() }()

	deadline := time.Now().Add(5 * time.Second)
	require.NoError(t, peer.SetDeadline(deadline))
	require.NoError(t, upstream.SetDeadline(deadline))

	handler := newHandler(func(context.Context) (net.Conn, error) {
		return worker, nil
	})

	request := httptest.NewRequestWithContext(ctx, http.MethodConnect, "ignored:443", nil)
	request.Header.Set("Authorization", bearer)

	response := hijacker{ResponseRecorder: httptest.NewRecorder(), client: client}
	done := make(chan struct{})

	go func() {
		defer close(done)

		handler.ServeHTTP(response, request)
	}()

	_, err := bufio.NewReader(upstream).ReadString('\n')
	require.NoError(t, err)

	reply, err := http.ReadResponse(bufio.NewReader(peer), request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, reply.StatusCode)

	// The relay reads this byte, but the worker never does.
	_, err = peer.Write([]byte("x"))
	require.NoError(t, err)

	// act
	cancel()

	// assert
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not unblock the relay")
	}
}
