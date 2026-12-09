//go:build integration

package store

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

var _ = Describe("Ticket write errors", func() {
	var (
		pool   *pgxpool.Pool
		data   *Store
		ticket model.Ticket
	)

	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	sessionID := model.AccessSessionID{7}

	BeforeEach(func(ctx SpecContext) {
		pool, data = newStore(ctx)
		projectID := model.ProjectID{1}
		addProject(ctx, data, projectID, "payments")
		user := addUser(ctx, data, "alice")
		asset := newSSHAsset(model.AssetID{4}, projectID, "host")
		addAsset(ctx, data, asset)
		ticket = model.Ticket{
			ID:        model.TicketID{5},
			AssetID:   asset.ID,
			UserID:    user.ID,
			CreatedAt: now,
			ExpiresAt: now.Add(time.Minute),
		}
		unit := data.NewUnit()
		unit.Tickets().Add(&ticket)
		Expect(unit.Commit(ctx)).To(Succeed())
	})

	It("rejects a duplicate ticket without changing the existing ticket", func(ctx SpecContext) {
		duplicate := ticket
		duplicate.ExpiresAt = now.Add(2 * time.Minute)
		unit := data.NewUnit()
		unit.Tickets().Add(&duplicate)

		Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("creating the ticket")))

		var expiresAt time.Time

		Expect(pool.QueryRow(ctx, "SELECT expires_at FROM tickets WHERE id = $1", ticket.ID.String()).Scan(&expiresAt)).To(Succeed())
		Expect(expiresAt).To(BeTemporally("==", ticket.ExpiresAt))
	})

	It("does not consume another ticket when the session ID is already in use", func(ctx SpecContext) {
		var redeemed model.Ticket

		unit := data.NewUnit()
		unit.Tickets().Redeem(ticket.ID, sessionID, now, &redeemed)
		Expect(unit.Commit(ctx)).To(Succeed())

		second := ticket
		second.ID = model.TicketID{6}
		unit = data.NewUnit()
		unit.Tickets().Add(&second)
		Expect(unit.Commit(ctx)).To(Succeed())

		unit = data.NewUnit()
		unit.Tickets().Redeem(second.ID, sessionID, now, &redeemed)
		Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("redeeming the ticket")))

		unit = data.NewUnit()
		unit.Tickets().Redeem(second.ID, model.AccessSessionID{8}, now, &redeemed)
		Expect(unit.Commit(ctx)).To(Succeed())
		Expect(redeemed.ID).To(Equal(second.ID))
	})

	It("rolls back a credential claim if the prepared target cannot be decoded", func(ctx SpecContext) {
		var redeemed, issued model.Ticket

		unit := data.NewUnit()
		unit.Tickets().Redeem(ticket.ID, sessionID, now, &redeemed)
		Expect(unit.Commit(ctx)).To(Succeed())

		_, err := pool.Exec(ctx, "UPDATE tickets SET prepared_target = jsonb_set(prepared_target, '{port}', '\"invalid\"') WHERE id = $1", ticket.ID.String())
		Expect(err).NotTo(HaveOccurred())

		unit = data.NewUnit()
		unit.Tickets().IssueCredential(sessionID, now, &issued)
		Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("reading prepared SSH target")))
		Expect(issued).To(BeZero())

		var unclaimed bool

		Expect(pool.QueryRow(ctx, "SELECT credential_issued_at IS NULL FROM tickets WHERE id = $1", ticket.ID.String()).Scan(&unclaimed)).To(Succeed())
		Expect(unclaimed).To(BeTrue())
	})
})
