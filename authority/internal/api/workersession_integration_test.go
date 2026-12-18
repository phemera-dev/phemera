//go:build integration

package api

import (
	"net/http/httptest"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/validate"
	"github.com/The127/go-clock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/authority/internal/secretengine/postgres"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1/authorityinternalv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
)

var _ = Describe("WorkerSessionService", func() {
	const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

	start := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	var (
		client  authorityinternalv1connect.WorkerSessionServiceClient
		tickets *service.Tickets
		setNow  func(time.Time)
		alice   model.UserID
		asset   *model.Asset
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data := storetest.New(ctx)
		Expect(postgres.CreateSchema(ctx, pool)).To(Succeed())

		var clk clock.Service

		clk, setNow = clock.NewMockClock(start)
		engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": postgres.New(pool)})
		authorizer := service.NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		assets := service.NewAssets(authorizer, data.Projects(), data.Assets(), data, engines, "test-engine")
		tickets = service.NewTickets(authorizer, data, clk)
		alice = storetest.AddUser(ctx, data, "alice")

		payments, err := service.NewProjects(data.Projects(), data).Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())
		storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{})

		asset, err = assets.CreateSSH(ctx, alice, "payments", "host", nil,
			service.SSHTargetInput{
				HostAddress: "host.example.com",
				Port:        2222,
				HostKey:     hostKey,
				UserName:    "deploy",
				Secret:      service.SSHSecretInput{Kind: model.SSHSecretKindPassword, Value: secret.NewBytes([]byte("test-password"))},
			})
		Expect(err).NotTo(HaveOccurred())

		ticketRedemptions := service.NewTicketRedemptions(authorizer, data, engines, clk)
		_, handler := authorityinternalv1connect.NewWorkerSessionServiceHandler(NewWorkerSessionService(ticketRedemptions),
			connect.WithInterceptors(validate.NewInterceptor()))
		server := httptest.NewServer(handler)
		DeferCleanup(server.Close)
		client = authorityinternalv1connect.NewWorkerSessionServiceClient(server.Client(), server.URL)
	})

	newTicket := func(ctx SpecContext) string {
		GinkgoHelper()

		ticket, err := tickets.Create(ctx, alice, asset.ID)
		Expect(err).NotTo(HaveOccurred())

		return ticket.ID.String()
	}

	prepare := func(ctx SpecContext, ticket string) (*connect.Response[authorityinternalv1.PrepareSessionResponse], error) {
		return client.PrepareSession(ctx, connect.NewRequest(&authorityinternalv1.PrepareSessionRequest{Ticket: ticket}))
	}

	issue := func(ctx SpecContext, ticketID, observedHostKey string) (*connect.Response[authorityinternalv1.IssueSessionCredentialResponse], error) {
		return client.IssueSessionCredential(ctx, connect.NewRequest(&authorityinternalv1.IssueSessionCredentialRequest{
			Ticket:          ticketID,
			ObservedHostKey: observedHostKey,
		}))
	}

	Describe("PrepareSession", func() {
		It("returns the host of the ticket's asset", func(ctx SpecContext) {
			response, err := prepare(ctx, newTicket(ctx))

			Expect(err).NotTo(HaveOccurred())
			Expect(response.Msg.GetHost()).To(Equal("host.example.com"))
			Expect(response.Msg.GetPort()).To(Equal(uint32(2222)))
			Expect(response.Msg.GetUserName()).To(Equal("deploy"))
			Expect(response.Msg.GetHostKey()).To(Equal(hostKey))
		}, SpecTimeout(30*time.Second))

		It("fails with permission_denied for a ticket that was redeemed before", func(ctx SpecContext) {
			ticket := newTicket(ctx)
			_, err := prepare(ctx, ticket)
			Expect(err).NotTo(HaveOccurred())

			_, err = prepare(ctx, ticket)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("fails with permission_denied for an expired ticket", func(ctx SpecContext) {
			ticket := newTicket(ctx)

			setNow(start.Add(service.TicketLifetime))

			_, err := prepare(ctx, ticket)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("fails with permission_denied for a value that is no ticket", func(ctx SpecContext) {
			_, err := prepare(ctx, "SHA256:nThbg6kXUpJWGl7E1IGOCspRomTxdCARLviKw6E5SY8")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("fails with invalid_argument for an empty ticket", func(ctx SpecContext) {
			_, err := prepare(ctx, "")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeInvalidArgument))
		}, SpecTimeout(30*time.Second))
	})

	Describe("IssueSessionCredential", func() {
		var ticketID string

		BeforeEach(func(ctx SpecContext) {
			ticketID = newTicket(ctx)
			_, err := prepare(ctx, ticketID)
			Expect(err).NotTo(HaveOccurred())
		})

		It("returns the asset's password for the asset's host key", func(ctx SpecContext) {
			response, err := issue(ctx, ticketID, hostKey)

			Expect(err).NotTo(HaveOccurred())
			Expect(response.Msg.GetPassword()).To(Equal("test-password"))
		}, SpecTimeout(30*time.Second))

		It("fails with permission_denied for a host key that isn't the asset's", func(ctx SpecContext) {
			_, err := issue(ctx, ticketID, "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE8o44L9g84+2d7Hm9VHYCBEaKHvrId0xV/jJBGV3qfb")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("fails with not_found once the credential was issued", func(ctx SpecContext) {
			_, err := issue(ctx, ticketID, hostKey)
			Expect(err).NotTo(HaveOccurred())

			_, err = issue(ctx, ticketID, hostKey)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeNotFound))
		}, SpecTimeout(30*time.Second))

		It("fails with invalid_argument for a ticket ID that isn't a UUID", func(ctx SpecContext) {
			_, err := issue(ctx, "invalid", hostKey)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeInvalidArgument))
		}, SpecTimeout(30*time.Second))
	})
})
