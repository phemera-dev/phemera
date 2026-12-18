//go:build integration

package service

import (
	"context"
	"errors"
	"time"

	"github.com/The127/go-clock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
	"github.com/phemera-dev/phemera/internal/secretengine/enginetest"
)

var _ = Describe("TicketRedemptions", func() {
	const (
		hostKey      = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"
		otherHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE8o44L9g84+2d7Hm9VHYCBEaKHvrId0xV/jJBGV3qfb"
	)

	start := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	var (
		assets            *Assets
		tickets           *Tickets
		ticketRedemptions *TicketRedemptions
		engine            *enginetest.FakeEngine
		setNow            func(time.Time)
		alice             model.UserID
		asset             *model.Asset
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)

		var clk clock.Service

		clk, setNow = clock.NewMockClock(start)
		engine = &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}}
		engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
		authorizer := NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		assets = NewAssets(authorizer, data.Projects(), data.Assets(), data, engines, "test-engine")
		tickets = NewTickets(authorizer, data, clk)
		ticketRedemptions = NewTicketRedemptions(authorizer, data, engines, clk)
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

	newTicket := func(ctx SpecContext, assetID model.AssetID) model.TicketID {
		GinkgoHelper()

		ticket, err := tickets.Create(ctx, alice, assetID)
		Expect(err).NotTo(HaveOccurred())

		return ticket.ID
	}

	Describe("Prepare", func() {
		It("returns the asset's host without its secret", func(ctx SpecContext) {
			prepared, err := ticketRedemptions.Prepare(ctx, newTicket(ctx, asset.ID))

			Expect(err).NotTo(HaveOccurred())
			Expect(prepared).To(Equal(PreparedSession{
				HostAddress: "bastion.example",
				Port:        2222,
				HostKey:     hostKey,
				UserName:    "deploy",
			}))
		})

		It("consumes the ticket if its owner's access was revoked before preparation", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)
			authorizer := ticketRedemptions.authorizer
			ticketRedemptions.authorizer = assetAccessFunc(func(_ context.Context, userID model.UserID, assetID model.AssetID) (*model.Asset, error) {
				Expect(userID).To(Equal(alice))
				Expect(assetID).To(Equal(asset.ID))

				return nil, ErrAssetAccessDenied
			})

			prepared, err := ticketRedemptions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(prepared).To(BeZero())

			ticketRedemptions.authorizer = authorizer
			_, err = ticketRedemptions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("redeems a ticket once", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)
			_, err := ticketRedemptions.Prepare(ctx, ticketID)
			Expect(err).NotTo(HaveOccurred())

			_, err = ticketRedemptions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("redeems a ticket until a minute after it was issued", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)

			setNow(start.Add(TicketLifetime - time.Millisecond))

			_, err := ticketRedemptions.Prepare(ctx, ticketID)

			Expect(err).NotTo(HaveOccurred())
		})

		It("refuses an expired ticket", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)

			setNow(start.Add(TicketLifetime))

			_, err := ticketRedemptions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("refuses a ticket that was never issued", func(ctx SpecContext) {
			_, err := ticketRedemptions.Prepare(ctx, model.TicketID{9})

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})
	})

	Describe("IssueCredential", func() {
		prepare := func(ctx SpecContext, assetID model.AssetID) model.TicketID {
			GinkgoHelper()

			ticketID := newTicket(ctx, assetID)
			_, err := ticketRedemptions.Prepare(ctx, ticketID)
			Expect(err).NotTo(HaveOccurred())

			return ticketID
		}

		It("returns the asset's password for the asset's host key", func(ctx SpecContext) {
			password, err := ticketRedemptions.IssueCredential(ctx, prepare(ctx, asset.ID), hostKey+" root@bastion")

			Expect(err).NotTo(HaveOccurred())
			Expect(string(password.Reveal())).To(Equal("the password"))
		})

		It("refuses to issue a credential after the ticket owner's access is revoked", func(ctx SpecContext) {
			var denied error

			checks := 0
			authorizer := ticketRedemptions.authorizer
			ticketRedemptions.authorizer = assetAccessFunc(func(ctx context.Context, userID model.UserID, assetID model.AssetID) (*model.Asset, error) {
				Expect(userID).To(Equal(alice))
				Expect(assetID).To(Equal(asset.ID))

				checks++

				if denied != nil {
					return nil, denied
				}

				return authorizer.authorizeAssetAccess(ctx, userID, assetID)
			})

			ticketID := prepare(ctx, asset.ID)

			Expect(checks).To(Equal(1))

			denied = ErrAssetAccessDenied
			password, err := ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(password.Reveal()).To(BeEmpty())
			Expect(checks).To(Equal(2))
			Expect(engine.Fetches).To(BeZero())

			// Restoring access must not revive the consumed credential claim.
			denied = nil
			_, err = ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
			Expect(engine.Fetches).To(BeZero())
		})

		It("consumes the credential claim even if fetching the password fails", func(ctx SpecContext) {
			ticketID := prepare(ctx, asset.ID)
			reference := secretengine.Reference(asset.SSH.Secret.Reference)
			value := engine.Values[reference]
			delete(engine.Values, reference)

			password, err := ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(secretengine.ErrNotFound))
			Expect(password.Reveal()).To(BeEmpty())
			Expect(engine.Fetches).To(Equal(1))

			engine.Values[reference] = value
			_, err = ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
			Expect(engine.Fetches).To(Equal(1))
		})

		It("issues the credential once", func(ctx SpecContext) {
			ticketID := prepare(ctx, asset.ID)
			_, err := ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)
			Expect(err).NotTo(HaveOccurred())

			_, err = ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
		})

		It("refuses a host key that isn't the asset's, and consumes the credential claim", func(ctx SpecContext) {
			ticketID := prepare(ctx, asset.ID)

			_, err := ticketRedemptions.IssueCredential(ctx, ticketID, otherHostKey)
			Expect(err).To(MatchError(ErrHostKeyMismatch))

			_, err = ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)
			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
		})

		It("refuses an expired ticket", func(ctx SpecContext) {
			ticketID := prepare(ctx, asset.ID)

			setNow(start.Add(TicketLifetime))

			_, err := ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
		})

		It("refuses an unredeemed ticket", func(ctx SpecContext) {
			_, err := ticketRedemptions.IssueCredential(ctx, newTicket(ctx, asset.ID), hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
			Expect(engine.Fetches).To(BeZero())
		})

		It("refuses a ticket whose preparation was denied, also after access is restored", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)
			authorizer := ticketRedemptions.authorizer
			ticketRedemptions.authorizer = assetAccessFunc(denyAccess)
			_, err := ticketRedemptions.Prepare(ctx, ticketID)
			Expect(err).To(MatchError(ErrAssetAccessDenied))

			ticketRedemptions.authorizer = authorizer
			password, err := ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
			Expect(password.Reveal()).To(BeEmpty())
			Expect(engine.Fetches).To(BeZero())
		})

		It("refuses a ticket whose preparation failed after the redemption", func(ctx SpecContext) {
			errAccessCheck := errors.New("the access check failed")
			ticketID := newTicket(ctx, asset.ID)
			authorizer := ticketRedemptions.authorizer
			ticketRedemptions.authorizer = assetAccessFunc(func(context.Context, model.UserID, model.AssetID) (*model.Asset, error) {
				return nil, errAccessCheck
			})
			_, err := ticketRedemptions.Prepare(ctx, ticketID)
			Expect(err).To(MatchError(errAccessCheck))

			ticketRedemptions.authorizer = authorizer
			password, err := ticketRedemptions.IssueCredential(ctx, ticketID, hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
			Expect(password.Reveal()).To(BeEmpty())
			Expect(engine.Fetches).To(BeZero())
		})

		It("refuses an unknown ticket", func(ctx SpecContext) {
			_, err := ticketRedemptions.IssueCredential(ctx, model.TicketID{9}, hostKey)

			Expect(err).To(MatchError(model.ErrTicketCredentialUnavailable))
		})

		It("refuses an asset whose user logs in with a private key", func(ctx SpecContext) {
			keyAsset, err := assets.CreateSSH(ctx, alice, "payments", "keyed", nil,
				SSHTargetInput{
					HostAddress: "keyed.example",
					Port:        22,
					HostKey:     hostKey,
					UserName:    "deploy",
					Secret:      SSHSecretInput{Kind: model.SSHSecretKindPrivateKey, Value: secret.NewBytes(newPrivateKey())},
				})
			Expect(err).NotTo(HaveOccurred())

			_, err = ticketRedemptions.IssueCredential(ctx, prepare(ctx, keyAsset.ID), hostKey)

			Expect(err).To(MatchError(ErrCredentialUnsupported))
		})
	})
})
