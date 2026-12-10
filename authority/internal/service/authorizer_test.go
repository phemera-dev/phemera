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
		authorizer = NewAuthorizer(data.Projects(), data.Roles())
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
})
