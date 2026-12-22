//go:build integration

package service

import (
	"context"
	"time"

	"github.com/The127/go-clock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/authority/internal/secretengine/enginetest"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
)

var _ = Describe("TicketValidation", func() {
	const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

	start := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	var (
		bindings          *Bindings
		tickets           *Tickets
		ticketRedemptions *TicketRedemptions
		ticketValidation  *TicketValidation
		setNow            func(time.Time)
		alice             model.UserID
		asset             *model.Asset
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)

		var clk clock.Service

		clk, setNow = clock.NewMockClock(start)
		engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}}
		engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
		authorizer := NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		assets := NewAssets(authorizer, data.Projects(), data.Assets(), data, engines, "test-engine")
		bindings = NewBindings(authorizer, data.Projects(), data.Roles(), data.Users(), data.Bindings(), data)
		tickets = NewTickets(authorizer, data, clk)
		ticketRedemptions = NewTicketRedemptions(authorizer, data, engines, clk)
		ticketValidation = NewTicketValidation(data.Tickets(), authorizer, clk)
		alice = storetest.AddUser(ctx, data, "alice")
		payments, err := NewProjects(data.Projects(), data).Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())
		storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{})
		asset, err = assets.CreateSSH(ctx, alice, "payments", "bastion", nil,
			SSHTargetInput{
				HostAddress: "bastion.example",
				Port:        2222,
				HostKey:     hostKey,
				UserName:    "deploy",
				Secret:      SSHSecretInput{Kind: model.SSHSecretKindPassword, Value: secret.NewBytes([]byte("the password"))},
			})
		Expect(err).NotTo(HaveOccurred())
	})

	newTicket := func(ctx SpecContext) model.TicketID {
		GinkgoHelper()

		ticket, err := tickets.Create(ctx, alice, asset.ID)
		Expect(err).NotTo(HaveOccurred())

		return ticket.ID
	}

	Describe("Check", func() {
		It("accepts a ticket repeatedly without consuming it", func(ctx SpecContext) {
			id := newTicket(ctx)

			Expect(ticketValidation.Check(ctx, id)).To(Succeed())
			Expect(ticketValidation.Check(ctx, id)).To(Succeed())

			_, err := ticketRedemptions.Prepare(ctx, id)
			Expect(err).NotTo(HaveOccurred())
		})

		It("refuses a redeemed ticket", func(ctx SpecContext) {
			id := newTicket(ctx)
			_, err := ticketRedemptions.Prepare(ctx, id)
			Expect(err).NotTo(HaveOccurred())

			err = ticketValidation.Check(ctx, id)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("refuses a ticket that was never issued", func(ctx SpecContext) {
			err := ticketValidation.Check(ctx, model.TicketID{9})

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("accepts a ticket just before its expiry time", func(ctx SpecContext) {
			id := newTicket(ctx)

			setNow(start.Add(TicketLifetime - time.Millisecond))

			err := ticketValidation.Check(ctx, id)

			Expect(err).NotTo(HaveOccurred())
		})

		It("refuses a ticket at its expiry time", func(ctx SpecContext) {
			id := newTicket(ctx)

			setNow(start.Add(TicketLifetime))

			err := ticketValidation.Check(ctx, id)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("refuses a ticket before its issuance time", func(ctx SpecContext) {
			id := newTicket(ctx)

			setNow(start.Add(-time.Millisecond))

			err := ticketValidation.Check(ctx, id)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("refuses revoked access without redeeming the ticket", func(ctx SpecContext) {
			id := newTicket(ctx)
			checks := 0
			ticketValidation.authorizer = assetAccessFunc(func(_ context.Context, userID model.UserID, assetID model.AssetID) (*model.Asset, error) {
				Expect(userID).To(Equal(alice))
				Expect(assetID).To(Equal(asset.ID))

				checks++

				return nil, ErrAssetAccessDenied
			})

			err := ticketValidation.Check(ctx, id)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(checks).To(Equal(1))

			_, err = ticketRedemptions.Prepare(ctx, id)
			Expect(err).NotTo(HaveOccurred())
		})

		It("rejects previously issued tickets after access revocation", func(ctx SpecContext) {
			id := newTicket(ctx)
			Expect(ticketValidation.Check(ctx, id)).To(Succeed())

			projectBindings, err := bindings.List(ctx, "payments")
			Expect(err).NotTo(HaveOccurred())

			var operatorBindingID model.BindingID

			for _, binding := range projectBindings {
				if binding.RoleName == "operator" && binding.UserName == "alice" {
					operatorBindingID = binding.ID
					break
				}
			}

			Expect(operatorBindingID).NotTo(BeZero())

			Expect(bindings.Delete(ctx, alice, "payments", operatorBindingID)).To(Succeed())
			Expect(ticketValidation.Check(ctx, id)).To(MatchError(ErrAssetAccessDenied))
		})
	})
})
