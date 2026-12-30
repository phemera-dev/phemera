package sshsession

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/phemera-dev/phemera/internal/hostport"
	"github.com/phemera-dev/phemera/internal/secret"
)

func dialGateway(ctx context.Context, address string, admissionTicket secret.String, config *tls.Config) (net.Conn, error) {
	conn, err := establishGateway(ctx, address, admissionTicket, config, dialTimeout)
	if err != nil {
		return nil, fmt.Errorf("connecting to the session-gateway at %q: %w", address, err)
	}

	return conn, nil
}

func establishGateway(ctx context.Context, address string, admissionTicket secret.String, config *tls.Config, timeout time.Duration) (net.Conn, error) {
	if err := hostport.ValidateDialAddress(address); err != nil {
		return nil, err
	}

	// Bound TCP, TLS and CONNECT establishment, not the SSH session.
	handshake, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dialer := tls.Dialer{Config: config}

	conn, err := dialer.DialContext(handshake, "tcp", address)
	if err != nil {
		if handshake.Err() != nil {
			return nil, context.Cause(handshake)
		}

		return nil, err
	}

	keep := false

	defer func() {
		if !keep {
			_ = conn.Close()
		}
	}()

	stop := context.AfterFunc(handshake, func() { _ = conn.Close() })
	defer stop()

	// Run has already checked the canonical UUID syntax of the ticket.
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: address},
		Host:   address,
		Header: http.Header{"Authorization": {"Bearer " + admissionTicket.Reveal()}},
	}

	if err := request.Write(conn); err != nil {
		return nil, connectIOError(handshake, "writing the CONNECT request failed")
	}

	// Bound response headers without imposing a limit on the SSH stream.
	reader := bufio.NewReader(io.LimitReader(conn, 64<<10))

	for {
		response, err := http.ReadResponse(reader, request)
		if err != nil {
			return nil, connectIOError(handshake, "reading the CONNECT response failed")
		}

		if response.StatusCode >= 100 && response.StatusCode < 200 && response.StatusCode != http.StatusSwitchingProtocols {
			continue
		}

		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return nil, fmt.Errorf("CONNECT returned HTTP status %d", response.StatusCode)
		}

		break
	}

	if !stop() {
		return nil, context.Cause(handshake)
	}

	if handshake.Err() != nil {
		return nil, context.Cause(handshake)
	}

	keep = true

	// Read from the same buffer so a coalesced SSH banner is not lost.
	return &gatewayConn{Conn: conn, reader: io.MultiReader(io.LimitReader(reader, int64(reader.Buffered())), conn)}, nil
}

// net/http puts a malformed response line into its error, and that line can hold the ticket.
func connectIOError(ctx context.Context, message string) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}

	return errors.New(message)
}

type gatewayConn struct {
	net.Conn
	reader io.Reader
}

func (c *gatewayConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
