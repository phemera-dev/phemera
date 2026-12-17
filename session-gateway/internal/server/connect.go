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

	// The CONNECT target never controls where we dial.
	dialer := net.Dialer{Timeout: 10 * time.Second}

	worker, err := dialer.DialContext(r.Context(), "tcp", g.proxy)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)

		return
	}

	defer func() { _ = worker.Close() }()

	if err := g.sendTicket(worker, ticket); err != nil {
		w.WriteHeader(http.StatusBadGateway)

		return
	}

	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}

	defer func() { _ = client.Close() }()

	g.relay(client, buffered.Reader, worker)
}

func (g gateway) relay(client net.Conn, input io.Reader, worker net.Conn) {
	// Either copy can be blocked writing to its destination during shutdown.
	stop := context.AfterFunc(g.ctx, func() {
		_ = worker.Close()
		_ = client.Close()
	})
	defer stop()

	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		_, _ = io.Copy(worker, input)
		_ = worker.Close()
	}()

	_, _ = io.Copy(client, worker)
	_ = worker.Close()
	_ = client.Close()

	<-done
}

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
