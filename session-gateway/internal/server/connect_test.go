package server

import (
	"bufio"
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

	"github.com/The127/go-clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGatewayRequiresOneTicketBeforeDialing(t *testing.T) {
	handler := gateway{clk: clock.NewSystemClock(), ctx: t.Context(), proxy: "invalid"}

	for _, headers := range [][]string{
		nil,
		{"Basic ticket"},
		{"Bearer "},
		{"Bearer a b"},
		{"Bearer\tticket"},
		{"Bearer ticket", "Bearer other"},
		{"Bearer " + strings.Repeat("x", 4096-len(preamble))},
	} {
		request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
		for _, header := range headers {
			request.Header.Add("Authorization", header)
		}

		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		assert.Equal(t, http.StatusUnauthorized, response.Code, "headers %q", headers)
	}
}

func TestGatewayRelaysToConfiguredWorkerRegardlessOfTarget(t *testing.T) {
	worker, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() { _ = worker.Close() }()

	server := httptest.NewTLSServer(gateway{clk: clock.NewSystemClock(), ctx: t.Context(), proxy: worker.Addr().String()})

	defer server.Close()

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	client, err := tls.Dial("tcp", server.Listener.Addr().String(), &tls.Config{
		RootCAs:    roots,
		MinVersion: tls.VersionTLS12,
	})
	require.NoError(t, err)

	defer func() { _ = client.Close() }()

	deadline := time.Now().Add(5 * time.Second)
	require.NoError(t, client.SetDeadline(deadline))

	_, err = io.WriteString(client, "CONNECT ignored:443 HTTP/1.1\r\nHost: ignored:443\r\nAuthorization: Bearer ticket\r\n\r\nhello")
	require.NoError(t, err)

	reader := bufio.NewReader(client)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)

	conn, err := worker.Accept()
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	require.NoError(t, conn.SetDeadline(deadline))

	const want = "phemera-session-v1 ticket\nhello"

	var got [len(want)]byte

	_, err = io.ReadFull(conn, got[:])
	require.NoError(t, err)
	assert.Equal(t, want, string(got[:]))

	_, err = io.WriteString(conn, "SSH-2.0-worker\r\n")
	require.NoError(t, err)

	line, err := reader.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "SSH-2.0-worker\r\n", line)
}

func TestGatewayRejectsConnectBodyBeforeDialing(t *testing.T) {
	handler := gateway{clk: clock.NewSystemClock(), ctx: t.Context(), proxy: "invalid"}
	request := httptest.NewRequest(http.MethodConnect, "ignored:443", strings.NewReader("body"))
	request.Header.Set("Authorization", "Bearer ticket")

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	assert.Equal(t, http.StatusBadRequest, response.Code)
}

func TestGatewayReturnsBadGatewayForValidTicketsWhenDialFails(t *testing.T) {
	// A missing port makes dialing fail deterministically without network access.
	handler := gateway{clk: clock.NewSystemClock(), ctx: t.Context(), proxy: "invalid"}
	maxTicket := strings.Repeat("x", 4096-len(preamble)-1)

	for _, header := range []string{"bearer ticket", "Bearer  ticket", "Bearer " + maxTicket} {
		request := httptest.NewRequest(http.MethodConnect, "ignored:443", nil)
		request.Header.Set("Authorization", header)

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)

		assert.Equal(t, http.StatusBadGateway, response.Code, "header length %d", len(header))
	}
}

func TestRelayCancellationUnblocksStalledWorker(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	client, peer := net.Pipe()
	defer func() { _ = peer.Close() }()

	worker, stalled := net.Pipe()
	defer func() { _ = stalled.Close() }()

	require.NoError(t, peer.SetDeadline(time.Now().Add(5*time.Second)))

	handler := gateway{ctx: ctx}
	done := make(chan struct{})

	go func() {
		defer close(done)

		handler.relay(client, bufio.NewReader(client), worker)
	}()

	response, err := http.ReadResponse(bufio.NewReader(peer), &http.Request{Method: http.MethodConnect})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)

	// net.Pipe is synchronous. The relay has consumed this byte when Write
	// returns, but cannot forward it because the worker peer never reads.
	_, err = peer.Write([]byte("x"))
	require.NoError(t, err)

	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not stop while the worker was stalled")
	}
}
