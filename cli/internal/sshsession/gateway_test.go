package sshsession

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

func TestGatewayTunnel(t *testing.T) {
	const (
		ticket     = "01234567-89ab-cdef-0123-456789abcdef"
		banner     = "SSH-2.0-test\r\n"
		streamSize = 128 * 1024 // 128 KiB
	)

	stream := strings.Repeat("x", streamSize)

	address, config := testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.ProtoMajor != 1 || r.Header.Get("Authorization") != "Bearer "+ticket || r.ContentLength != 0 {
			t.Error("invalid CONNECT request")

			w.WriteHeader(http.StatusBadRequest)

			return
		}

		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)

			return
		}

		defer func() { _ = conn.Close() }()

		if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"+banner); err != nil {
			t.Error(err)

			return
		}

		var payload [4]byte

		if _, err := io.ReadFull(conn, payload[:]); err != nil || string(payload[:]) != "ping" {
			t.Errorf("unexpected payload: %q, %v", payload[:], err)

			return
		}

		if _, err := io.WriteString(conn, "pong"+stream); err != nil {
			t.Error(err)
		}
	})

	conn, err := dialGateway(context.Background(), address, secret.New(ticket), config)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	var gotBanner [len(banner)]byte

	if _, err := io.ReadFull(conn, gotBanner[:]); err != nil || string(gotBanner[:]) != banner {
		t.Fatalf("banner = %q, %v", gotBanner[:], err)
	}

	if _, err := io.WriteString(conn, "ping"); err != nil {
		t.Fatal(err)
	}

	var gotPong [4]byte

	if _, err := io.ReadFull(conn, gotPong[:]); err != nil || string(gotPong[:]) != "pong" {
		t.Fatalf("response = %q, %v", gotPong[:], err)
	}

	var gotStream [streamSize]byte

	if _, err := io.ReadFull(conn, gotStream[:]); err != nil || string(gotStream[:]) != stream {
		t.Fatalf("SSH stream was truncated after CONNECT: %v", err)
	}
}

func TestGatewayRejectsHTTPError(t *testing.T) {
	const ticket = "9a735bfb-9035-4e07-977d-5f5a6939595b"

	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)

		_, _ = io.WriteString(w, ticket)
	})

	conn, err := dialGateway(context.Background(), address, secret.New(ticket), config)
	if conn != nil || err == nil || !strings.Contains(err.Error(), address) || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), ticket) {
		t.Fatalf("unexpected result: %v, %v", conn, err)
	}
}

func TestGatewayRejectsUntrustedCertificate(t *testing.T) {
	address, _ := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("ticket sent before TLS verification")

		w.WriteHeader(http.StatusOK)
	})

	conn, err := dialGateway(context.Background(), address, secret.New("9a735bfb-9035-4e07-977d-5f5a6939595b"), &tls.Config{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS12})
	if conn != nil || err == nil || !strings.Contains(err.Error(), address) {
		t.Fatalf("unexpected result: %v, %v", conn, err)
	}
}

func TestGatewayRejectsWrongHostname(t *testing.T) {
	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("ticket sent before hostname verification")

		w.WriteHeader(http.StatusOK)
	})

	config.ServerName = "wrong.invalid"

	conn, err := dialGateway(context.Background(), address, secret.New("9a735bfb-9035-4e07-977d-5f5a6939595b"), config)
	if conn != nil || err == nil || !strings.Contains(err.Error(), address) {
		t.Fatalf("unexpected result: %v, %v", conn, err)
	}
}

func TestGatewayCancellation(t *testing.T) {
	entered := make(chan struct{})
	address, config := testGateway(t, func(_ http.ResponseWriter, r *http.Request) {
		close(entered)

		<-r.Context().Done()
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		conn, err := dialGateway(ctx, address, secret.New("9a735bfb-9035-4e07-977d-5f5a6939595b"), config)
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
		if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), address) {
			t.Fatalf("unexpected error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not interrupt CONNECT")
	}
}

func TestGatewayDeadline(t *testing.T) {
	address, config := testGateway(t, func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	conn, err := dialGateway(ctx, address, secret.New("9a735bfb-9035-4e07-977d-5f5a6939595b"), config)
	if conn != nil {
		_ = conn.Close()

		t.Fatal("CONNECT unexpectedly succeeded")
	}

	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), address) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGatewayUnavailable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	address := listener.Addr().String()

	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	conn, err := dialGateway(context.Background(), address, secret.New("9a735bfb-9035-4e07-977d-5f5a6939595b"), &tls.Config{MinVersion: tls.VersionTLS12})
	if conn != nil || err == nil || !strings.Contains(err.Error(), address) {
		t.Fatalf("unexpected result: %v, %v", conn, err)
	}
}

func TestGatewayRejectsMalformedOrOversizedResponseWithoutLeakingTicket(t *testing.T) {
	const ticket = "9a735bfb-9035-4e07-977d-5f5a6939595b"

	for name, response := range map[string]string{
		"malformed": "not HTTP " + ticket + "\r\n\r\n",
		"oversized": "HTTP/1.1 200 Connection Established\r\nX-Large: " + strings.Repeat("x", 64<<10) + "\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
				conn, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Error(err)

					return
				}

				defer func() { _ = conn.Close() }()

				_, _ = io.WriteString(conn, response)
			})

			conn, err := dialGateway(context.Background(), address, secret.New(ticket), config)
			if conn != nil {
				_ = conn.Close()

				t.Fatal("invalid CONNECT response accepted")
			}

			if err == nil || !strings.Contains(err.Error(), address) || strings.Contains(err.Error(), ticket) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestGatewayRejectsInvalidAddresses(t *testing.T) {
	for _, address := range []string{"", ":8443", "0.0.0.0:8443", "[::]:8443", "https://gateway.example:443", "gateway.example:0", "gateway.example:65536"} {
		t.Run(address, func(t *testing.T) {
			conn, err := dialGateway(context.Background(), address, secret.New("9a735bfb-9035-4e07-977d-5f5a6939595b"), &tls.Config{MinVersion: tls.VersionTLS12})
			if conn != nil {
				_ = conn.Close()

				t.Fatal("invalid gateway address accepted")
			}

			if err == nil || !strings.Contains(err.Error(), address) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestGatewayStopsWhenEstablishmentTimeoutExpires(t *testing.T) {
	address, config := testGateway(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	watchdog := time.AfterFunc(5*time.Second, cancel)
	defer watchdog.Stop()

	conn, err := establishGateway(ctx, address, secret.New(ticketID), config, time.Second)
	if conn != nil {
		_ = conn.Close()

		t.Fatal("CONNECT unexpectedly succeeded")
	}

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if ctx.Err() != nil {
		t.Fatalf("caller context ended: %v", ctx.Err())
	}
}

func TestGatewayAcceptsInformationalResponses(t *testing.T) {
	const banner = "SSH-2.0-test\r\n"

	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)

			return
		}

		defer func() { _ = conn.Close() }()

		if _, err := io.WriteString(conn, "HTTP/1.1 100 Continue\r\n\r\nHTTP/1.1 103 Early Hints\r\n\r\nHTTP/1.1 200 Connection Established\r\n\r\n"+banner); err != nil {
			t.Error(err)
		}
	})

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	var got [len(banner)]byte
	if _, err := io.ReadFull(conn, got[:]); err != nil || string(got[:]) != banner {
		t.Fatalf("banner = %q, %v", got[:], err)
	}
}

func TestGatewayLimitsCumulativeResponseHeaderBytes(t *testing.T) {
	response := strings.Repeat("HTTP/1.1 103 Early Hints\r\nX-Large: "+strings.Repeat("x", 24<<10)+"\r\n\r\n", 3) + "HTTP/1.1 200 Connection Established\r\n\r\n"
	assertGatewayRejectsRawResponse(t, response, "reading the CONNECT response failed")
}

func TestGatewayRejectsSwitchingProtocols(t *testing.T) {
	assertGatewayRejectsRawResponse(t, "HTTP/1.1 101 Switching Protocols\r\n\r\nHTTP/1.1 200 Connection Established\r\n\r\n", "101")
}

func assertGatewayRejectsRawResponse(t *testing.T, response, wantError string) {
	t.Helper()

	address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)

			return
		}

		defer func() { _ = conn.Close() }()

		_, _ = io.WriteString(conn, response)
	})

	conn, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
	if conn != nil {
		_ = conn.Close()

		t.Fatal("invalid CONNECT response accepted")
	}

	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), wantError) {
		t.Errorf("error = %q, want %q", err, wantError)
	}

	if !strings.Contains(err.Error(), address) {
		t.Errorf("error omits gateway address: %v", err)
	}

	if strings.Contains(err.Error(), ticketID) {
		t.Error("error contains admission ticket")
	}
}
