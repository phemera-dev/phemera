//go:build integration

package service

import (
	"context"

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
		alice    model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		_, data = storetest.New(ctx)
		projects = NewProjects(data.Projects(), data)
		roles = NewRoles(NewAuthorizer(data.Projects(), data.Roles(), data.Assets()), data.Projects(), data.Roles(), data)
		alice = storetest.AddUser(ctx, data, "alice")
	})

	newPaymentsOfAlice := func(ctx context.Context) *model.Project {
		GinkgoHelper()

		project, err := projects.Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())

		return project
	}

	Describe("Create", func() {
		It("returns the new role in the project with the name", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)
			permissions := model.ProjectPermissions{CreateRoles: true, Bind: true}

			role, err := roles.Create(ctx, alice, "payments", "operator", permissions, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(role.ID).NotTo(BeZero())
			Expect(role.ProjectID).To(Equal(project.ID))
			Expect(role.Name).To(Equal("operator"))
			Expect(role.Permissions).To(Equal(permissions))
		})

		It("returns the new role with its asset rules", func(ctx SpecContext) {
			newPaymentsOfAlice(ctx)

			assetRules := []model.AssetRule{
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}},
			}

			role, err := roles.Create(ctx, alice, "payments", "operator", model.ProjectPermissions{}, assetRules)

			Expect(err).NotTo(HaveOccurred())
			Expect(role.AssetRules).To(Equal(assetRules))
		})

		It("stores the asset rules of the new role", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)

			assetRules := []model.AssetRule{
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}},
			}

			_, err := roles.Create(ctx, alice, "payments", "operator", model.ProjectPermissions{}, assetRules)
			Expect(err).NotTo(HaveOccurred())

			stored, err := data.Roles().FindByProjectIDAndName(ctx, project.ID, "operator")

			Expect(err).NotTo(HaveOccurred())
			Expect(stored.AssetRules).To(Equal(assetRules))
		})

		It("creates no role for an asset rule without a label selector", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)

			_, err := roles.Create(ctx, alice, "payments", "operator", model.ProjectPermissions{}, []model.AssetRule{{}})

			Expect(err).To(MatchError(ContainSubstring("an asset rule needs a label selector")))

			_, err = data.Roles().FindByProjectIDAndName(ctx, project.ID, "operator")

			Expect(err).To(MatchError(model.ErrRoleNotFound))
		})

		It("returns ErrRoleNameTaken for a name that a role of the project has", func(ctx SpecContext) {
			newPaymentsOfAlice(ctx)

			_, err := roles.Create(ctx, alice, "payments", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())

			_, err = roles.Create(ctx, alice, "payments", "operator", model.ProjectPermissions{}, nil)

			Expect(err).To(MatchError(model.ErrRoleNameTaken))
		})

		It("lets a user who may only create roles and escalate create a role with permissions they lack", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)
			bob := storetest.AddUser(ctx, data, "bob")
			storetest.AddBoundRole(ctx, data, project.ID, bob, "role-author", model.ProjectPermissions{CreateRoles: true, Escalate: true})

			role, err := roles.Create(ctx, bob, "payments", "binder", model.ProjectPermissions{CreateBindings: true, Bind: true}, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(role.Permissions).To(Equal(model.ProjectPermissions{CreateBindings: true, Bind: true}))
		})

		DescribeTable("returns ErrPermissionDenied and creates no role for a user",
			func(ctx SpecContext, heldPermissions *model.ProjectPermissions) {
				project := newPaymentsOfAlice(ctx)
				bob := storetest.AddUser(ctx, data, "bob")

				if heldPermissions != nil {
					storetest.AddBoundRole(ctx, data, project.ID, bob, "held", *heldPermissions)
				}

				_, err := roles.Create(ctx, bob, "payments", "operator", model.ProjectPermissions{}, nil)

				Expect(err).To(MatchError(ErrPermissionDenied))

				_, err = data.Roles().FindByProjectIDAndName(ctx, project.ID, "operator")

				Expect(err).To(MatchError(model.ErrRoleNotFound))
			},
			Entry("without a role in the project", nil),
			Entry("who may create roles but not escalate", &model.ProjectPermissions{CreateRoles: true}),
			Entry("who may escalate but not create roles", &model.ProjectPermissions{Escalate: true}),
			Entry("who holds every permission but these two", &model.ProjectPermissions{
				CreateBindings:    true,
				Bind:              true,
				CreateAssets:      true,
				UpdateAssetLabels: true,
			}),
		)

		It("returns ErrPermissionDenied to a user who may create roles only in another project", func(ctx SpecContext) {
			newPaymentsOfAlice(ctx)

			_, err := projects.Create(ctx, storetest.AddUser(ctx, data, "bob"), "billing")
			Expect(err).NotTo(HaveOccurred())

			_, err = roles.Create(ctx, alice, "billing", "operator", model.ProjectPermissions{}, nil)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied, not ErrRoleNameTaken, to a user without the permissions", func(ctx SpecContext) {
			newPaymentsOfAlice(ctx)
			bob := storetest.AddUser(ctx, data, "bob")

			_, err := roles.Create(ctx, bob, "payments", "project-administrator", model.ProjectPermissions{}, nil)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied for a project that doesn't exist", func(ctx SpecContext) {
			_, err := roles.Create(ctx, alice, "payments", "operator", model.ProjectPermissions{}, nil)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})
	})

	Describe("List", func() {
		It("returns the roles of the project, ordered by name", func(ctx SpecContext) {
			newPaymentsOfAlice(ctx)

			everyAsset := []model.AssetRule{{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}}}
			prodAssets := []model.AssetRule{{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}}}

			operator, err := roles.Create(ctx, alice, "payments", "operator", model.ProjectPermissions{CreateRoles: true}, prodAssets)
			Expect(err).NotTo(HaveOccurred())
			auditor, err := roles.Create(ctx, alice, "payments", "auditor", model.ProjectPermissions{Bind: true}, everyAsset)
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
