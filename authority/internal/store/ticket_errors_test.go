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

	It("rolls back redemption if a later write fails", func(ctx SpecContext) {
		var redeemed model.Ticket

		unit := data.NewUnit()
		unit.Tickets().Redeem(ticket.ID, now, &redeemed)
		unit.Tickets().Add(&ticket)
		Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("creating the ticket")))

		unit = data.NewUnit()
		unit.Tickets().Redeem(ticket.ID, now, &redeemed)
		Expect(unit.Commit(ctx)).To(Succeed())
	})

	It("rolls back marking the ticket prepared if a later write fails", func(ctx SpecContext) {
		var redeemed model.Ticket

		unit := data.NewUnit()
		unit.Tickets().Redeem(ticket.ID, now, &redeemed)
		Expect(unit.Commit(ctx)).To(Succeed())

		unit = data.NewUnit()
		unit.Tickets().MarkPrepared(ticket.ID, now)
		unit.Tickets().Add(&ticket)
		Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("creating the ticket")))

		unit = data.NewUnit()
		unit.Tickets().MarkPrepared(ticket.ID, now)
		Expect(unit.Commit(ctx)).To(Succeed())
	})

	It("rolls back a credential claim if a later write fails", func(ctx SpecContext) {
		var redeemed, issued model.Ticket

		unit := data.NewUnit()
		unit.Tickets().Redeem(ticket.ID, now, &redeemed)
		unit.Tickets().MarkPrepared(ticket.ID, now)
		Expect(unit.Commit(ctx)).To(Succeed())

		unit = data.NewUnit()
		unit.Tickets().IssueCredential(ticket.ID, now, &issued)
		unit.Tickets().Add(&ticket)
		Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("creating the ticket")))

		unit = data.NewUnit()
		unit.Tickets().IssueCredential(ticket.ID, now, &issued)
		Expect(unit.Commit(ctx)).To(Succeed())
	})
})
