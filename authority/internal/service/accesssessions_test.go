//go:build integration

package service

import (
	"context"
	"time"

	"github.com/The127/go-clock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

var _ = Describe("AccessSessions", func() {
	const (
		hostKey      = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"
		otherHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE8o44L9g84+2d7Hm9VHYCBEaKHvrId0xV/jJBGV3qfb"
	)

	start := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	var (
		assets   *Assets
		tickets  *Tickets
		sessions *AccessSessions
		engine   *fakeEngine
		setNow   func(time.Time)
		alice    model.UserID
		asset    *model.Asset
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)

		var clk clock.Service

		clk, setNow = clock.NewMockClock(start)
		engine = &fakeEngine{values: map[secretengine.Reference][]byte{}}
		engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
		assets = NewAssets(data.Projects(), data.Assets(), data, engines, "test-engine")
		tickets = NewTickets(data, clk)
		sessions = NewAccessSessions(data, engines, clk)
		alice = storetest.AddUser(ctx, data, "alice")

		_, err := NewProjects(data.Projects(), data).Create(ctx, "payments")
		Expect(err).NotTo(HaveOccurred())

		asset, err = assets.CreateSSH(ctx, "payments", "bastion", nil,
			model.SSHTarget{Host: "bastion.example", Port: 2222, HostKey: hostKey, UserName: "deploy"},
			SSHSecretInput{Kind: model.SSHSecretKindPassword, Value: secret.NewBytes([]byte("the password"))})
		Expect(err).NotTo(HaveOccurred())
	})

	newTicket := func(ctx SpecContext, assetID model.AssetID) model.TicketID {
		GinkgoHelper()

		ticket, err := tickets.Create(ctx, alice, assetID)
		Expect(err).NotTo(HaveOccurred())

		return ticket.ID
	}

	Describe("Prepare", func() {
		It("returns a new session and the asset's host without its secret", func(ctx SpecContext) {
			prepared, err := sessions.Prepare(ctx, newTicket(ctx, asset.ID))

			Expect(err).NotTo(HaveOccurred())
			Expect(prepared.ID).NotTo(BeZero())
			Expect(prepared.Target).To(Equal(model.SSHTarget{
				Host:     "bastion.example",
				Port:     2222,
				HostKey:  hostKey,
				UserName: "deploy",
			}))
		})

		It("consumes the ticket if its owner's access was revoked before preparation", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)
			sessions.authorize = func(_ context.Context, userID model.UserID, assetID model.AssetID) bool {
				Expect(userID).To(Equal(alice))
				Expect(assetID).To(Equal(asset.ID))

				return false
			}

			prepared, err := sessions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(prepared).To(BeZero())

			sessions.authorize = bindingsAllowAssetAccess
			_, err = sessions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("redeems a ticket once", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)
			_, err := sessions.Prepare(ctx, ticketID)
			Expect(err).NotTo(HaveOccurred())

			_, err = sessions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("redeems a ticket until a minute after it was issued", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)

			setNow(start.Add(TicketLifetime - time.Millisecond))

			_, err := sessions.Prepare(ctx, ticketID)

			Expect(err).NotTo(HaveOccurred())
		})

		It("refuses an expired ticket", func(ctx SpecContext) {
			ticketID := newTicket(ctx, asset.ID)

			setNow(start.Add(TicketLifetime))

			_, err := sessions.Prepare(ctx, ticketID)

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})

		It("refuses a ticket that was never issued", func(ctx SpecContext) {
			_, err := sessions.Prepare(ctx, model.TicketID{9})

			Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
		})
	})

	Describe("IssueCredential", func() {
		prepare := func(ctx SpecContext, assetID model.AssetID) model.AccessSessionID {
			GinkgoHelper()

			prepared, err := sessions.Prepare(ctx, newTicket(ctx, assetID))
			Expect(err).NotTo(HaveOccurred())

			return prepared.ID
		}

		It("returns the asset's password for the asset's host key", func(ctx SpecContext) {
			password, err := sessions.IssueCredential(ctx, prepare(ctx, asset.ID), hostKey+" root@bastion")

			Expect(err).NotTo(HaveOccurred())
			Expect(string(password.Reveal())).To(Equal("the password"))
		})

		It("refuses to issue a credential after the ticket owner's access is revoked", func(ctx SpecContext) {
			allowed := true
			checks := 0
			sessions.authorize = func(_ context.Context, userID model.UserID, assetID model.AssetID) bool {
				Expect(userID).To(Equal(alice))
				Expect(assetID).To(Equal(asset.ID))

				checks++

				return allowed
			}

			sessionID := prepare(ctx, asset.ID)

			Expect(checks).To(Equal(1))

			allowed = false
			password, err := sessions.IssueCredential(ctx, sessionID, hostKey)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(password.Reveal()).To(BeEmpty())
			Expect(checks).To(Equal(2))
			Expect(engine.fetches).To(BeZero())

			// Restoring access must not revive the consumed credential claim.
			allowed = true
			_, err = sessions.IssueCredential(ctx, sessionID, hostKey)

			Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
			Expect(engine.fetches).To(BeZero())
		})

		It("consumes the credential claim even if fetching the password fails", func(ctx SpecContext) {
			sessionID := prepare(ctx, asset.ID)
			reference := secretengine.Reference(asset.SSH.Secret.Reference)
			value := engine.values[reference]
			delete(engine.values, reference)

			password, err := sessions.IssueCredential(ctx, sessionID, hostKey)

			Expect(err).To(MatchError(secretengine.ErrNotFound))
			Expect(password.Reveal()).To(BeEmpty())
			Expect(engine.fetches).To(Equal(1))

			engine.values[reference] = value
			_, err = sessions.IssueCredential(ctx, sessionID, hostKey)

			Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
			Expect(engine.fetches).To(Equal(1))
		})

		It("issues the credential once", func(ctx SpecContext) {
			sessionID := prepare(ctx, asset.ID)
			_, err := sessions.IssueCredential(ctx, sessionID, hostKey)
			Expect(err).NotTo(HaveOccurred())

			_, err = sessions.IssueCredential(ctx, sessionID, hostKey)

			Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
		})

		It("refuses a host key that isn't the asset's, and ends the session", func(ctx SpecContext) {
			sessionID := prepare(ctx, asset.ID)

			_, err := sessions.IssueCredential(ctx, sessionID, otherHostKey)
			Expect(err).To(MatchError(ErrHostKeyMismatch))

			_, err = sessions.IssueCredential(ctx, sessionID, hostKey)
			Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
		})

		It("refuses a session whose ticket expired", func(ctx SpecContext) {
			sessionID := prepare(ctx, asset.ID)

			setNow(start.Add(TicketLifetime))

			_, err := sessions.IssueCredential(ctx, sessionID, hostKey)

			Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
		})

		It("refuses a session that was never prepared", func(ctx SpecContext) {
			_, err := sessions.IssueCredential(ctx, model.AccessSessionID{9}, hostKey)

			Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
		})

		It("refuses an asset whose user logs in with a private key", func(ctx SpecContext) {
			keyAsset, err := assets.CreateSSH(ctx, "payments", "keyed", nil,
				model.SSHTarget{Host: "keyed.example", Port: 22, HostKey: hostKey, UserName: "deploy"},
				SSHSecretInput{Kind: model.SSHSecretKindPrivateKey, Value: secret.NewBytes(newPrivateKey())})
			Expect(err).NotTo(HaveOccurred())

			_, err = sessions.IssueCredential(ctx, prepare(ctx, keyAsset.ID), hostKey)

			Expect(err).To(MatchError(ErrCredentialUnsupported))
		})
	})
})
