// Package gateway relays CONNECT requests to the configured SSH worker.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/internal/preamble"
	"github.com/phemera-dev/phemera/internal/secret"
	admission "github.com/phemera-dev/phemera/internal/ticket"
)

// DialWorker opens a connection to the configured SSH worker.
type DialWorker func(context.Context) (net.Conn, error)

// TCPWorker always dials address, regardless of the CONNECT target.
func TCPWorker(address string) DialWorker {
	dialer := net.Dialer{Timeout: 10 * time.Second}

	return func(ctx context.Context) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp", address)
	}
}

const checkTimeout = 5 * time.Second

type handler struct {
	clk     clock.Service
	dial    DialWorker
	tickets admission.Checker
}

// New returns an admission-checking HTTP/1 CONNECT handler
func New(dial DialWorker, clk clock.Service, tickets admission.Checker) http.Handler {
	return handler{dial: dial, clk: clk, tickets: tickets}
}

func (g handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		http.NotFound(w, r)

		return
	}

	scheme, ticket, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	ticket = strings.TrimLeft(ticket, " ")

	admissionTicket := secret.New(ticket)
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(r.Header.Values("Authorization")) != 1 || !preamble.ValidTicket(ticket) ||
		!admission.ValidID(admissionTicket) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	logger := logging.FromContext(r.Context())

	if g.tickets == nil {
		w.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	checkCtx, cancel := context.WithTimeout(r.Context(), checkTimeout)

	err := g.tickets.Check(checkCtx, admissionTicket)
	if err == nil {
		err = checkCtx.Err()
	}

	cancel()

	if err != nil {
		if errors.Is(err, admission.ErrInvalid) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.WriteHeader(http.StatusUnauthorized)
		} else {
			logger.Error("checking the ticket with the authority failed")
			w.WriteHeader(http.StatusServiceUnavailable)
		}

		return
	}

	worker, err := g.dial(r.Context())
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

	relay(r.Context(), client, buffered.Reader, worker)
}

func relay(ctx context.Context, client net.Conn, input io.Reader, worker net.Conn) {
	closeBoth := func() {
		_ = worker.Close()
		_ = client.Close()
	}

	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()

	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	done := make(chan struct{}, 2)
	forward := func(dst io.Writer, src io.Reader) {
		_, _ = io.Copy(dst, src)

		done <- struct{}{}
	}

	go forward(worker, input)
	go forward(client, worker)

	<-done
	closeBoth()
	<-done
}

func (g handler) sendTicket(worker net.Conn, ticket string) error {
	if err := worker.SetWriteDeadline(g.clk.Now().Add(10 * time.Second)); err != nil {
		return err
	}

	if _, err := fmt.Fprintf(worker, "%s%s\n", preamble.Prefix, ticket); err != nil {
		return err
	}

	return worker.SetWriteDeadline(time.Time{})
}
