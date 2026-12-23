// Package server serves HTTPS with the session-gateway's settings.
package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/internal/certreload"
	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/internal/systemd"
	"github.com/phemera-dev/phemera/internal/ticket"
	"github.com/phemera-dev/phemera/session-gateway/internal/authority"
	"github.com/phemera-dev/phemera/session-gateway/internal/config"
	"github.com/phemera-dev/phemera/session-gateway/internal/gateway"
)

const shutdownTimeout = 10 * time.Second

// Run serves HTTPS on the listen address of cfg until ctx ends or serving
// fails. It relays CONNECT requests and picks up new certificate
// files without a restart.
func Run(ctx context.Context, cfg config.Config) error {
	logger := logging.FromContext(ctx)

	certificate, err := certreload.Load(cfg.TLS.CertFile, cfg.TLS.KeyFile)
	if err != nil {
		return fmt.Errorf("loading the TLS certificate: %w", err)
	}

	notifier, err := systemd.Open()
	if err != nil {
		return err
	}

	defer func() {
		_ = notifier.Close()
	}()

	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(ctx, "tcp", cfg.ListenAddress)
	if err != nil {
		return fmt.Errorf("listening for HTTPS clients: %w", err)
	}

	logger.Info("session-gateway listening", "address", listener.Addr().String())

	serving, stopServing := context.WithCancel(ctx)
	defer stopServing()

	go certificate.Watch(serving)

	server := New(serving, cfg.SSHProxyAddress, &tls.Config{GetCertificate: certificate.Get}, authority.NewClient(cfg.AuthorityInternalAPIAddress))
	served := make(chan error, 1)

	go func() {
		// ServeTLS uses TLSConfig's certificate when the file names are empty.
		served <- server.ServeTLS(listener, "", "")
	}()

	err = notifier.Ready()
	if err != nil {
		logger.Error("telling systemd that the session-gateway is ready", "error", err)
	}

	var serveErr error

	select {
	case serveErr = <-served:
	case <-ctx.Done():
	}

	err = notifier.Stopping()
	if err != nil {
		logger.Error("telling systemd that the session-gateway is stopping", "error", err)
	}

	if serveErr != nil {
		return fmt.Errorf("serving HTTPS clients: %w", serveErr)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	err = server.Shutdown(shutdownCtx)
	if err != nil {
		return fmt.Errorf("shutting down the session-gateway: %w", err)
	}

	return nil
}

// New builds the HTTPS gateway for a caller-supplied listener.
// Canceling ctx also stops hijacked sessions.
func New(ctx context.Context, sshProxyAddress string, tlsConfig *tls.Config, tickets ticket.Checker) *http.Server {
	// CONNECT uses Hijack, which is only available over HTTP/1.
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)

	return &http.Server{
		Protocols:         protocols,
		Handler:           gateway.New(gateway.TCPWorker(sshProxyAddress), clock.NewSystemClock(), tickets),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
	}
}
