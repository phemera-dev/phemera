package server

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/internal/logging"
)

type gateway struct {
	ctx   context.Context
	clk   clock.Service
	proxy string
}

func (g gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		http.NotFound(w, r)

		return
	}

	scheme, ticket, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	ticket = strings.TrimLeft(ticket, " ")

	if !ok || !strings.EqualFold(scheme, "Bearer") || len(r.Header.Values("Authorization")) != 1 || !validTicket(ticket) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	if r.ProtoMajor != 1 || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	logger := logging.FromContext(r.Context())

	// The CONNECT target never controls where we dial.
	dialer := net.Dialer{Timeout: 10 * time.Second}

	worker, err := dialer.DialContext(r.Context(), "tcp", g.proxy)
	if err != nil {
		logger.Error("dialing ssh-proxy", "error", err)
		w.WriteHeader(http.StatusBadGateway)

		return
	}

	defer func() { _ = worker.Close() }()

	if err := g.sendTicket(worker, ticket); err != nil {
		logger.Error("sending preamble to ssh-proxy", "error", err)
		w.WriteHeader(http.StatusBadGateway)

		return
	}

	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		logger.Error("hijacking CONNECT connection", "error", err)
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	defer func() { _ = client.Close() }()

	if err := client.SetDeadline(time.Time{}); err != nil {
		logger.Error("clearing CONNECT deadlines", "error", err)

		return
	}

	g.relay(client, buffered.Reader, worker)
}

func (g gateway) relay(client net.Conn, input io.Reader, worker net.Conn) {
	closeBoth := func() {
		_ = worker.Close()
		_ = client.Close()
	}

	stop := context.AfterFunc(g.ctx, closeBoth)
	defer stop()

	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	// On clean EOF forward the FIN (or TLS close_notify) and let the
	// reverse direction drain. A failed copy must interrupt both sides.
	done := make(chan bool, 2)
	forward := func(dst net.Conn, src io.Reader) {
		_, err := io.Copy(dst, src)
		if err == nil {
			if writer, ok := dst.(interface{ CloseWrite() error }); ok {
				err = writer.CloseWrite()
			} else {
				err = net.ErrClosed
			}
		}

		done <- err == nil
	}

	go forward(worker, input)
	go forward(client, worker)

	if clean := <-done; !clean {
		closeBoth()
	} else {
		// A peer may never finish its half of the session.
		deadline := g.clk.Now().Add(halfCloseTimeout)
		if client.SetDeadline(deadline) != nil || worker.SetDeadline(deadline) != nil {
			closeBoth()
		}
	}

	<-done
}

// halfCloseTimeout is how long the other side gets to finish after one side
// half-closes, counted from the half-close, not from the last byte.
const halfCloseTimeout = 30 * time.Second

const preamble = "phemera-session-v1 "

// Match the worker's single-line preamble and its 4096-byte limit.
func validTicket(ticket string) bool {
	if ticket == "" || len(preamble)+len(ticket)+1 > 4096 {
		return false
	}

	for _, b := range []byte(ticket) {
		if b < '!' || b > '~' {
			return false
		}
	}

	return true
}

func (g gateway) sendTicket(worker net.Conn, ticket string) error {
	if err := worker.SetWriteDeadline(g.clk.Now().Add(10 * time.Second)); err != nil {
		return err
	}

	if _, err := fmt.Fprintf(worker, "%s%s\n", preamble, ticket); err != nil {
		return err
	}

	return worker.SetWriteDeadline(time.Time{})
}
