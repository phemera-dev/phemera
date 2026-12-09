//go:build integration

package service

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
)

var _ = Describe("Roles", func() {
	var (
		data     *store.Store
		projects *Projects
		roles    *Roles
		carol    model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		_, data = storetest.New(ctx)
		projects = NewProjects(data.Projects(), data)
		roles = NewRoles(data.Projects(), data.Roles(), data)
		carol = storetest.AddUser(ctx, data, "carol")
	})

	Describe("Create", func() {
		It("returns the new role in the project with the name", func(ctx SpecContext) {
			project, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())

			permissions := model.ProjectPermissions{CreateRoles: true, Bind: true}

			role, err := roles.Create(ctx, "payments", "operator", permissions, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(role.ID).NotTo(BeZero())
			Expect(role.ProjectID).To(Equal(project.ID))
			Expect(role.Name).To(Equal("operator"))
			Expect(role.Permissions).To(Equal(permissions))
		})

		It("returns the new role with its asset rules", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())

			assetRules := []model.AssetRule{
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}},
			}

			role, err := roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, assetRules)

			Expect(err).NotTo(HaveOccurred())
			Expect(role.AssetRules).To(Equal(assetRules))
		})

		It("stores the asset rules of the new role", func(ctx SpecContext) {
			project, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())

			assetRules := []model.AssetRule{
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}},
			}

			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, assetRules)
			Expect(err).NotTo(HaveOccurred())

			stored, err := data.Roles().FindByProjectIDAndName(ctx, project.ID, "operator")

			Expect(err).NotTo(HaveOccurred())
			Expect(stored.AssetRules).To(Equal(assetRules))
		})

		It("creates no role for an asset rule without a label selector", func(ctx SpecContext) {
			project, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())

			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, []model.AssetRule{{}})

			Expect(err).To(MatchError(ContainSubstring("an asset rule needs a label selector")))

			_, err = data.Roles().FindByProjectIDAndName(ctx, project.ID, "operator")

			Expect(err).To(MatchError(model.ErrRoleNotFound))
		})

		It("returns ErrRoleNameTaken for a name that a role of the project has", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())

			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, nil)

			Expect(err).To(MatchError(model.ErrRoleNameTaken))
		})

		It("returns ErrProjectNotFound for a project that doesn't exist", func(ctx SpecContext) {
			_, err := roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, nil)

			Expect(err).To(MatchError(model.ErrProjectNotFound))
		})
	})

	Describe("List", func() {
		It("returns the roles of the project, ordered by name", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())

			everyAsset := []model.AssetRule{{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}}}
			prodAssets := []model.AssetRule{{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}}}

			operator, err := roles.Create(ctx, "payments", "operator", model.ProjectPermissions{CreateRoles: true}, prodAssets)
			Expect(err).NotTo(HaveOccurred())
			auditor, err := roles.Create(ctx, "payments", "auditor", model.ProjectPermissions{Bind: true}, everyAsset)
			Expect(err).NotTo(HaveOccurred())

			Expect(roles.List(ctx, "payments")).To(HaveExactElements(
				Equal(auditor),
				Equal(operator),
				HaveField("Name", "project-administrator"),
			))
		})

		It("returns ErrProjectNotFound for a project that doesn't exist", func(ctx SpecContext) {
			_, err := roles.List(ctx, "payments")

			Expect(err).To(MatchError(model.ErrProjectNotFound))
		})
	})
})
