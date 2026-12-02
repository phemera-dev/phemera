//go:build integration

package store

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

var _ = Describe("TicketReadWriter", func() {
	var (
		pool   *pgxpool.Pool
		data   *Store
		unit   model.Unit
		ticket model.Ticket
	)

	issuedAt := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	expiresAt := issuedAt.Add(time.Minute)

	BeforeEach(func(ctx SpecContext) {
		var dbPool *pgxpool.Pool

		dbPool, data = newStore(ctx)
		pool = dbPool
		projectID := model.ProjectID{1}
		addProject(ctx, data, projectID, "payments")
		alice := addUser(ctx, data, "alice")
		asset := newSSHAsset(model.AssetID{4}, projectID, "host")
		addAsset(ctx, data, asset)

		ticket = model.Ticket{
			ID:        model.TicketID{5},
			AssetID:   asset.ID,
			UserID:    alice.ID,
			CreatedAt: issuedAt,
			ExpiresAt: expiresAt,
		}
		unit = data.NewUnit()
		unit.Tickets().Add(&ticket)
	})

	Describe("Add", func() {
		It("stores the asset, the user and the times of the ticket", func(ctx SpecContext) {
			Expect(unit.Commit(ctx)).To(Succeed())

			var (
				assetID, userID      string
				createdAt, expiresAt time.Time
			)

			row := pool.QueryRow(ctx, "SELECT asset_id::text, user_id::text, created_at, expires_at FROM tickets WHERE id = $1", ticket.ID.String())
			Expect(row.Scan(&assetID, &userID, &createdAt, &expiresAt)).To(Succeed())
			Expect(assetID).To(Equal(ticket.AssetID.String()))
			Expect(userID).To(Equal(ticket.UserID.String()))
			Expect(createdAt).To(BeTemporally("==", ticket.CreatedAt))
			Expect(expiresAt).To(BeTemporally("==", ticket.ExpiresAt))
		})

		It("sets the ticket version from the inserted row", func(ctx SpecContext) {
			Expect(unit.Commit(ctx)).To(Succeed())

			var xmin pgtype.Uint32

			Expect(pool.QueryRow(ctx, "SELECT xmin FROM tickets WHERE id = $1", ticket.ID.String()).Scan(&xmin)).To(Succeed())
			Expect(xmin.Valid).To(BeTrue())
			Expect(ticket.Version).To(Equal(xmin.Uint32))
		})

		It("rejects a ticket if its asset disappears before commit", func(ctx SpecContext) {
			_, err := pool.Exec(ctx, "DELETE FROM assets WHERE id = $1", ticket.AssetID.String())
			Expect(err).NotTo(HaveOccurred())
			Expect(unit.Commit(ctx)).To(MatchError(model.ErrAssetNotFound))
			Expect(count(ctx, pool, "tickets")).To(Equal(0))
		})

		It("rejects a ticket if its user disappears before commit", func(ctx SpecContext) {
			_, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1", ticket.UserID.String())
			Expect(err).NotTo(HaveOccurred())
			Expect(unit.Commit(ctx)).To(MatchError(model.ErrUserNotFound))
			Expect(count(ctx, pool, "tickets")).To(Equal(0))
		})
	})

	When("the ticket is stored", func() {
		sessionID := model.GatewaySessionID{7}

		BeforeEach(func(ctx SpecContext) {
			Expect(unit.Commit(ctx)).To(Succeed())
		})

		redeem := func(ctx SpecContext, id model.TicketID, now time.Time) (model.Ticket, error) {
			var redeemed model.Ticket

			redeeming := data.NewUnit()
			redeeming.Tickets().Redeem(id, sessionID, now, &redeemed)

			return redeemed, redeeming.Commit(ctx)
		}

		issue := func(ctx SpecContext, id model.GatewaySessionID, now time.Time) (model.Ticket, error) {
			var issued model.Ticket

			issuing := data.NewUnit()
			issuing.Tickets().IssueCredential(id, now, &issued)

			return issued, issuing.Commit(ctx)
		}

		Describe("Redeem", func() {
			It("returns the ticket and records the session", func(ctx SpecContext) {
				redeemed, err := redeem(ctx, ticket.ID, issuedAt.Add(time.Second))

				Expect(err).NotTo(HaveOccurred())
				Expect(redeemed.ID).To(Equal(ticket.ID))
				Expect(redeemed.AssetID).To(Equal(ticket.AssetID))
				Expect(redeemed.UserID).To(Equal(ticket.UserID))
				Expect(redeemed.CreatedAt).To(BeTemporally("==", issuedAt))
				Expect(redeemed.ExpiresAt).To(BeTemporally("==", expiresAt))

				var storedSessionID string

				Expect(pool.QueryRow(ctx, "SELECT session_id::text FROM tickets WHERE id = $1", ticket.ID.String()).Scan(&storedSessionID)).To(Succeed())
				Expect(storedSessionID).To(Equal(sessionID.String()))
			})

			It("redeems a ticket once", func(ctx SpecContext) {
				_, err := redeem(ctx, ticket.ID, issuedAt.Add(time.Second))
				Expect(err).NotTo(HaveOccurred())

				_, err = redeem(ctx, ticket.ID, issuedAt.Add(2*time.Second))

				Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
			})

			It("refuses an expired ticket", func(ctx SpecContext) {
				_, err := redeem(ctx, ticket.ID, expiresAt)

				Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
			})

			It("refuses a ticket that doesn't exist", func(ctx SpecContext) {
				_, err := redeem(ctx, model.TicketID{9}, issuedAt)

				Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
			})
		})

		Describe("IssueCredential", func() {
			It("refuses a session before its ticket is redeemed", func(ctx SpecContext) {
				_, err := issue(ctx, sessionID, issuedAt.Add(time.Second))

				Expect(err).To(MatchError(model.ErrGatewaySessionNotFound))
			})

			When("the ticket is redeemed", func() {
				BeforeEach(func(ctx SpecContext) {
					_, err := redeem(ctx, ticket.ID, issuedAt.Add(time.Second))
					Expect(err).NotTo(HaveOccurred())
				})

				It("returns the session's ticket", func(ctx SpecContext) {
					issued, err := issue(ctx, sessionID, issuedAt.Add(2*time.Second))

					Expect(err).NotTo(HaveOccurred())
					Expect(issued.ID).To(Equal(ticket.ID))
					Expect(issued.AssetID).To(Equal(ticket.AssetID))
				})

				It("issues the credential once", func(ctx SpecContext) {
					_, err := issue(ctx, sessionID, issuedAt.Add(2*time.Second))
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(3*time.Second))

					Expect(err).To(MatchError(model.ErrGatewaySessionNotFound))
				})

				It("refuses a session whose ticket expired", func(ctx SpecContext) {
					_, err := issue(ctx, sessionID, expiresAt)

					Expect(err).To(MatchError(model.ErrGatewaySessionNotFound))
				})

				It("refuses another session", func(ctx SpecContext) {
					_, err := issue(ctx, model.GatewaySessionID{8}, issuedAt.Add(2*time.Second))

					Expect(err).To(MatchError(model.ErrGatewaySessionNotFound))
				})
			})
		})
	})
})
