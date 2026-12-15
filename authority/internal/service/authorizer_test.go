//go:build integration

package service

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
)

var _ = Describe("Authorizer", func() {
	var (
		data       *store.Store
		authorizer *Authorizer
		projects   *Projects
		payments   *model.Project
		carol      model.UserID
		alice      model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		var err error

		_, data = storetest.New(ctx)
		authorizer = NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		projects = NewProjects(data.Projects(), data)
		carol = storetest.AddUser(ctx, data, "carol")
		payments, err = projects.Create(ctx, carol, "payments")
		Expect(err).NotTo(HaveOccurred())

		alice = storetest.AddUser(ctx, data, "alice")
	})

	Describe("authorizeInProject", func() {
		It("returns the project to a user with a role that has the permission", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "role-author", model.ProjectPermissions{CreateRoles: true})

			project, err := authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles)

			Expect(err).NotTo(HaveOccurred())
			Expect(project).To(Equal(payments))
		})

		It("returns the project to a user who has each permission from another role", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "role-author", model.ProjectPermissions{CreateRoles: true})
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "escalator", model.ProjectPermissions{Escalate: true})

			project, err := authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles, canEscalate)

			Expect(err).NotTo(HaveOccurred())
			Expect(project).To(Equal(payments))
		})

		It("returns ErrPermissionDenied to a user without a role in the project", func(ctx SpecContext) {
			_, err := authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied to a user whose role lacks the permission", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "binder", model.ProjectPermissions{CreateBindings: true, Bind: true})

			_, err := authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied to a user who has only the first of two permissions", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "role-author", model.ProjectPermissions{CreateRoles: true})

			_, err := authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles, canEscalate)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied to a user who has only the second of two permissions", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "escalator", model.ProjectPermissions{Escalate: true})

			_, err := authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles, canEscalate)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied when only another user has the role with the permission", func(ctx SpecContext) {
			bob := storetest.AddUser(ctx, data, "bob")
			storetest.AddBoundRole(ctx, data, payments.ID, bob, "role-author", model.ProjectPermissions{CreateRoles: true})

			_, err := authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied to a user who has the permission only in another project", func(ctx SpecContext) {
			billing, err := projects.Create(ctx, carol, "billing")
			Expect(err).NotTo(HaveOccurred())
			storetest.AddBoundRole(ctx, data, billing.ID, alice, "role-author", model.ProjectPermissions{CreateRoles: true})

			_, err = authorizer.authorizeInProject(ctx, alice, "payments", canCreateRoles)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied for a project that doesn't exist", func(ctx SpecContext) {
			_, err := authorizer.authorizeInProject(ctx, alice, "billing", canCreateRoles)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied to a user ID that no user has", func(ctx SpecContext) {
			_, err := authorizer.authorizeInProject(ctx, model.UserID{}, "payments", canCreateRoles)

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied for a call that names no permission, also to a user with a role", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "role-author", model.ProjectPermissions{CreateRoles: true})

			_, err := authorizer.authorizeInProject(ctx, alice, "payments")

			Expect(err).To(MatchError(ErrPermissionDenied))
		})
	})

	Describe("authorizeAssetAccess", func() {
		var bastion *model.Asset

		BeforeEach(func(ctx SpecContext) {
			bastion = storetest.AddSSHAsset(ctx, data, payments.ID, "bastion", map[string]string{"env": "prod", "team": "payments"})
		})

		It("allows a user with a role whose asset rule names labels that the asset has", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{"env": "prod"})

			asset, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(asset.ID).To(Equal(bastion.ID))
			Expect(asset.Labels).To(Equal(bastion.Labels))
		})

		It("allows a user with a role whose asset rule selects every asset", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).NotTo(HaveOccurred())
		})

		It("allows a user when only the second asset rule of the role selects the asset", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator",
				map[string]string{"env": "staging"}, map[string]string{"team": "payments"})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).NotTo(HaveOccurred())
		})

		It("allows a user when only the second of their roles selects the asset", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "a-staging-operator", map[string]string{"env": "staging"})
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "b-prod-operator", map[string]string{"env": "prod"})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).NotTo(HaveOccurred())
		})

		It("returns ErrAssetAccessDenied and no asset to a user without a role in the asset's project", func(ctx SpecContext) {
			asset, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
			Expect(asset).To(BeNil())
		})

		It("returns ErrAssetAccessDenied to the project's creator, whose role has no asset rule", func(ctx SpecContext) {
			_, err := authorizer.authorizeAssetAccess(ctx, carol, bastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})

		It("returns ErrAssetAccessDenied to a user whose role has every permission and no asset rule", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "second-administrator", model.ProjectPermissions{
				CreateRoles:       true,
				Escalate:          true,
				CreateBindings:    true,
				Bind:              true,
				CreateAssets:      true,
				UpdateAssetLabels: true,
			})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})

		It("returns ErrAssetAccessDenied when the asset has another value for a label of the rule", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{"env": "staging"})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})

		It("returns ErrAssetAccessDenied when the asset has only one of the two labels of the rule", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{"env": "prod", "tier": "db"})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})

		It("returns ErrAssetAccessDenied when only another user has the role that selects the asset", func(ctx SpecContext) {
			bob := storetest.AddUser(ctx, data, "bob")
			storetest.AddBoundAssetRole(ctx, data, payments.ID, bob, "operator", map[string]string{})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})

		It("returns ErrAssetAccessDenied to a user whose role selects every asset of another project", func(ctx SpecContext) {
			billing, err := projects.Create(ctx, carol, "billing")
			Expect(err).NotTo(HaveOccurred())
			storetest.AddBoundAssetRole(ctx, data, billing.ID, alice, "operator", map[string]string{})

			_, err = authorizer.authorizeAssetAccess(ctx, alice, bastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})

		It("returns ErrAssetAccessDenied for an asset of another project that has the labels of the role's asset rule", func(ctx SpecContext) {
			billing, err := projects.Create(ctx, carol, "billing")
			Expect(err).NotTo(HaveOccurred())

			billingBastion := storetest.AddSSHAsset(ctx, data, billing.ID, "bastion", map[string]string{"env": "prod", "team": "payments"})
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{"env": "prod"})

			_, err = authorizer.authorizeAssetAccess(ctx, alice, billingBastion.ID)

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})

		It("returns ErrAssetAccessDenied for an asset that doesn't exist, also to a user whose role selects every asset", func(ctx SpecContext) {
			storetest.AddBoundAssetRole(ctx, data, payments.ID, alice, "operator", map[string]string{})

			_, err := authorizer.authorizeAssetAccess(ctx, alice, model.AssetID{1})

			Expect(err).To(MatchError(ErrAssetAccessDenied))
		})
	})
})
