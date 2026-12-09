//go:build integration

package service

import (
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
)

var _ = Describe("Projects", func() {
	var (
		pool     *pgxpool.Pool
		data     *store.Store
		projects *Projects
		alice    model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = storetest.New(ctx)
		projects = NewProjects(data.Projects(), data)
		alice = storetest.AddUser(ctx, data, "alice")
	})

	countRoles := func(ctx SpecContext) int {
		GinkgoHelper()

		var roles int

		Expect(pool.QueryRow(ctx, "SELECT count(*) FROM roles").Scan(&roles)).To(Succeed())

		return roles
	}

	Describe("Create", func() {
		It("returns the new project, which List then returns too", func(ctx SpecContext) {
			project, err := projects.Create(ctx, alice, "payments")

			Expect(err).NotTo(HaveOccurred())
			Expect(project.Name).To(Equal("payments"))
			Expect(project.ID).NotTo(BeZero())
			Expect(projects.List(ctx)).To(ConsistOf(project))
		})

		It("creates the role project-administrator in the new project, with every permission and no asset rules", func(ctx SpecContext) {
			project, err := projects.Create(ctx, alice, "payments")
			Expect(err).NotTo(HaveOccurred())

			roles, err := data.Roles().ListForProjectID(ctx, project.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(roles).To(HaveLen(1))
			Expect(roles[0].Name).To(Equal("project-administrator"))
			Expect(roles[0].Permissions).To(Equal(model.ProjectPermissions{
				CreateRoles:       true,
				Escalate:          true,
				CreateBindings:    true,
				Bind:              true,
				CreateAssets:      true,
				UpdateAssetLabels: true,
			}))
			Expect(roles[0].AssetRules).To(BeEmpty())
		})

		It("gives the role project-administrator to the creator and to nobody else", func(ctx SpecContext) {
			storetest.AddUser(ctx, data, "bob")

			project, err := projects.Create(ctx, alice, "payments")
			Expect(err).NotTo(HaveOccurred())

			bindings, err := data.Bindings().ListForProjectID(ctx, project.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(bindings).To(HaveLen(1))
			Expect(bindings[0].RoleName).To(Equal("project-administrator"))
			Expect(bindings[0].UserName).To(Equal("alice"))
		})

		It("gives the role of a second project to its creator and not to the creator of the first", func(ctx SpecContext) {
			bob := storetest.AddUser(ctx, data, "bob")

			_, err := projects.Create(ctx, alice, "payments")
			Expect(err).NotTo(HaveOccurred())

			billing, err := projects.Create(ctx, bob, "billing")
			Expect(err).NotTo(HaveOccurred())

			Expect(data.Bindings().ListForProjectID(ctx, billing.ID)).To(HaveExactElements(HaveField("UserName", "bob")))
		})

		It("stores neither the project nor the role for a creator who doesn't exist", func(ctx SpecContext) {
			_, err := projects.Create(ctx, model.UserID{1}, "payments")

			Expect(err).To(MatchError(model.ErrUserNotFound))
			Expect(projects.List(ctx)).To(BeEmpty())
			Expect(countRoles(ctx)).To(Equal(0))
		})

		It("returns ErrProjectNameTaken for a name that a project has, and stores no second role", func(ctx SpecContext) {
			_, err := projects.Create(ctx, alice, "payments")
			Expect(err).NotTo(HaveOccurred())

			_, err = projects.Create(ctx, alice, "payments")

			Expect(err).To(MatchError(model.ErrProjectNameTaken))
			Expect(countRoles(ctx)).To(Equal(1))
		})
	})
})
