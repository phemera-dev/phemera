//go:build integration

package service

import (
	"github.com/The127/go-clock"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
)

var _ = Describe("Tickets", func() {
	var (
		pool     *pgxpool.Pool
		data     *store.Store
		tickets  *Tickets
		alice    model.UserID
		payments *model.Project
		asset    *model.Asset
	)

	storedTickets := func(ctx SpecContext) int {
		GinkgoHelper()

		var count int
		Expect(pool.QueryRow(ctx, "SELECT count(*) FROM tickets").Scan(&count)).To(Succeed())

		return count
	}

	BeforeEach(func(ctx SpecContext) {
		var err error

		pool, data = storetest.New(ctx)
		authorizer := NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		tickets = NewTickets(authorizer, data, clock.NewSystemClock())
		alice = storetest.AddUser(ctx, data, "alice")

		payments, err = NewProjects(data.Projects(), data).Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())

		asset = storetest.AddSSHAsset(ctx, data, payments.ID, "bastion", map[string]string{"env": "prod"})
	})

	Describe("Create", func() {
		It("returns a ticket for the user and the asset, with a new ID on every call", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{"env": "prod"})

			first, err := tickets.Create(ctx, alice, asset.ID)
			Expect(err).NotTo(HaveOccurred())

			second, err := tickets.Create(ctx, alice, asset.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(first.UserID).To(Equal(alice))
			Expect(first.AssetID).To(Equal(asset.ID))
			Expect(first.ID).NotTo(BeZero())
			Expect(second.ID).NotTo(BeZero())
			Expect(second.ID).NotTo(Equal(first.ID))
		})

		It("returns ErrAssetAccessDenied to a user without a role that selects the asset, and stores no ticket", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{"env": "staging"})

			ticket, err := tickets.Create(ctx, alice, asset.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(ticket).To(BeNil())
			Expect(storedTickets(ctx)).To(BeZero())
		})

		It("returns ErrAssetAccessDenied for an asset that doesn't exist, and stores no ticket", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{})

			ticket, err := tickets.Create(ctx, alice, model.AssetID{1})

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(ticket).To(BeNil())
			Expect(storedTickets(ctx)).To(BeZero())
		})
	})
})
