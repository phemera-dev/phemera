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
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/phemera-dev/phemera/internal/secret"
)

func dialGateway(ctx context.Context, address string, admissionTicket secret.String, config *tls.Config) (net.Conn, error) {
	conn, err := establishGateway(ctx, address, admissionTicket, config)
	if err != nil {
		return nil, fmt.Errorf("connecting to the session-gateway at %q: %w", address, err)
	}

	return conn, nil
}

func establishGateway(ctx context.Context, address string, admissionTicket secret.String, config *tls.Config) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || strings.ContainsAny(host, " /?#@\t\r\n%\\") {
		return nil, errors.New("want a gateway address in host:port format")
	}

	ip, _ := netip.ParseAddr(host)
	if ip.IsUnspecified() {
		return nil, errors.New("want a client-reachable gateway host")
	}

	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return nil, errors.New("want a valid gateway port")
	}

	// Bound TCP, TLS and CONNECT establishment, not the SSH session.
	handshake, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	dialer := tls.Dialer{Config: config}

	conn, err := dialer.DialContext(handshake, "tcp", address)
	if err != nil {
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

	deadline, _ := handshake.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}

	// Run has already checked the canonical UUID syntax of the ticket.
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: address},
		Host:   address,
		Header: http.Header{"Authorization": {"Bearer " + admissionTicket.Reveal()}},
	}

	if err := request.Write(conn); err != nil {
		return nil, connectIOError(handshake, err, "writing the CONNECT request failed")
	}

	// Bound response headers without imposing a limit on the SSH stream.
	reader := bufio.NewReader(io.LimitReader(conn, 64<<10))

	response, err := http.ReadResponse(reader, request)
	if err != nil {
		return nil, connectIOError(handshake, err, "reading the CONNECT response failed")
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("CONNECT returned HTTP status %d", response.StatusCode)
	}

	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, err
	}

	stop()

	if err := handshake.Err(); err != nil {
		return nil, err
	}

	keep = true

	// Read from the same buffer so a coalesced SSH banner is not lost.
	return &gatewayConn{Conn: conn, reader: io.MultiReader(io.LimitReader(reader, int64(reader.Buffered())), conn)}, nil
}

// Do not return arbitrary request or response text, which could contain the
// admission ticket. A socket deadline may fire just before the context timer.
func connectIOError(ctx context.Context, err error, message string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if errors.Is(err, os.ErrDeadlineExceeded) {
		return context.DeadlineExceeded
	}

	return errors.New(message)
}

type gatewayConn struct {
	net.Conn
	reader io.Reader
}

func (c *gatewayConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
