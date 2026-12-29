package server

import (
	"crypto/tls"
	"net/http"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/validate"
	"github.com/The127/go-clock"

	"github.com/phemera-dev/phemera/authority/internal/api"
	"github.com/phemera-dev/phemera/authority/internal/config"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1/authorityinternalv1connect"
	"github.com/phemera-dev/phemera/internal/certreload"
	"github.com/phemera-dev/phemera/internal/handlererrors"
	"github.com/phemera-dev/phemera/internal/requestlog"
	"github.com/phemera-dev/phemera/internal/strictjson"
)

// requestlog comes first, so it logs the code the client gets after
// handlererrors has changed it.
func interceptors(clk clock.Service, loginSessions api.LoginSessionLookup) []connect.Interceptor {
	return []connect.Interceptor{
		requestlog.Interceptor(clk),
		handlererrors.Interceptor(),
		api.NewLoginSessionInterceptor(loginSessions, authorityv1connect.LoginServiceLoginProcedure),
		validate.NewInterceptor(),
	}
}

// externalAPIServer serves plain HTTP if certificate is nil.
func externalAPIServer(
	address string,
	sessionGatewayAddress string,
	certificate *certreload.Certificate,
	clk clock.Service,
	logins *service.Logins,
	projects *service.Projects,
	roles *service.Roles,
	assets *service.Assets,
	bindings *service.Bindings,
	tickets *service.Tickets,
	loginSessions api.LoginSessionLookup,
) *http.Server {
	options := connect.WithHandlerOptions(
		connect.WithInterceptors(interceptors(clk, loginSessions)...),
		strictjson.HandlerOption(),
	)

	mux := http.NewServeMux()
	mux.Handle(api.NewLoginServiceHandler(logins, options))
	mux.Handle(authorityv1connect.NewProjectServiceHandler(api.NewProjectService(projects), options))
	mux.Handle(authorityv1connect.NewRoleServiceHandler(api.NewRoleService(roles), options))
	mux.Handle(authorityv1connect.NewAssetServiceHandler(api.NewAssetService(assets), options))
	mux.Handle(authorityv1connect.NewBindingServiceHandler(api.NewBindingService(bindings), options))
	mux.Handle(authorityv1connect.NewTicketServiceHandler(api.NewTicketService(tickets, sessionGatewayAddress), options))

	var tlsConfig *tls.Config
	if certificate != nil {
		tlsConfig = &tls.Config{GetCertificate: certificate.Get}
	}

	return newServer(address, tlsConfig, mux)
}

func internalAPIServer(
	cfg config.InternalAPI,
	certificate *certreload.Certificate,
	clk clock.Service,
	ticketRedemptions *service.TicketRedemptions,
	ticketValidation *service.TicketValidation,
) *http.Server {
	options := connect.WithInterceptors(
		requestlog.Interceptor(clk),
		handlererrors.Interceptor(),
		workloadAuthentication{devAllowUnauthenticated: cfg.DevAllowUnauthenticated},
		validate.NewInterceptor(),
	)

	mux := http.NewServeMux()
	mux.Handle(authorityinternalv1connect.NewWorkerSessionServiceHandler(api.NewWorkerSessionService(ticketRedemptions), options))
	mux.Handle(authorityinternalv1connect.NewTicketValidationServiceHandler(api.NewTicketValidationService(ticketValidation), options))

	return newServer(cfg.ListenAddress, &tls.Config{GetCertificate: certificate.Get}, mux)
}

func newServer(address string, tlsConfig *tls.Config, handler http.Handler) *http.Server {
	// gRPC clients need HTTP/2, and Connect clients use HTTP/1.1 by default.
	var protocols http.Protocols
	protocols.SetHTTP1(true)

	if tlsConfig != nil {
		protocols.SetHTTP2(true)
	} else {
		protocols.SetUnencryptedHTTP2(true)
	}

	return &http.Server{
		Addr:              address,
		Handler:           handler,
		Protocols:         &protocols,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 5 * time.Second,
		// Every method is unary with a small request. A streaming method
		// needs its own limit.
		ReadTimeout: 10 * time.Second,
	}
}
