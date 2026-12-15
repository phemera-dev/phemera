//go:build integration

package service

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
)

var _ = Describe("Bindings", func() {
	var (
		units    model.UnitFactory
		projects *Projects
		roles    *Roles
		bindings *Bindings
		alice    model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)
		units = data
		authorizer := NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		projects = NewProjects(data.Projects(), data)
		roles = NewRoles(authorizer, data.Projects(), data.Roles(), data)
		bindings = NewBindings(authorizer, data.Projects(), data.Roles(), data.Users(), data.Bindings(), data)
		alice = storetest.AddUser(ctx, data, "alice")
	})

	newProjectOfAliceWithOperator := func(ctx context.Context, name string) *model.Project {
		GinkgoHelper()

		project, err := projects.Create(ctx, alice, name)
		Expect(err).NotTo(HaveOccurred())

		_, err = roles.Create(ctx, alice, name, "operator", model.ProjectPermissions{}, nil)
		Expect(err).NotTo(HaveOccurred())

		return project
	}

	Describe("Create", func() {
		It("returns the new binding with the stored names of its role and user", func(ctx SpecContext) {
			project := newProjectOfAliceWithOperator(ctx, "payments")
			storetest.AddUser(ctx, units, "bob")

			binding, err := bindings.Create(ctx, alice, "payments", "operator", "Bob")

			Expect(err).NotTo(HaveOccurred())
			Expect(binding.ID).NotTo(BeZero())
			Expect(binding.ProjectID).To(Equal(project.ID))
			Expect(binding.RoleName).To(Equal("operator"))
			Expect(binding.UserName).To(Equal("bob"))
		})

		It("lets a user who may create bindings and bind give themselves a role with permissions they lack", func(ctx SpecContext) {
			project := newProjectOfAliceWithOperator(ctx, "payments")
			bob := storetest.AddUser(ctx, units, "bob")
			storetest.AddBoundRole(ctx, units, project.ID, bob, "binder", model.ProjectPermissions{CreateBindings: true, Bind: true})

			binding, err := bindings.Create(ctx, bob, "payments", "project-administrator", "bob")

			Expect(err).NotTo(HaveOccurred())
			Expect(binding.RoleName).To(Equal("project-administrator"))
			Expect(binding.UserName).To(Equal("bob"))
		})

		DescribeTable("returns ErrPermissionDenied and creates no binding for a user who gives themselves a role",
			func(ctx SpecContext, heldPermissions *model.ProjectPermissions) {
				project := newProjectOfAliceWithOperator(ctx, "payments")
				bob := storetest.AddUser(ctx, units, "bob")

				if heldPermissions != nil {
					storetest.AddBoundRole(ctx, units, project.ID, bob, "held", *heldPermissions)
				}

				_, err := bindings.Create(ctx, bob, "payments", "project-administrator", "bob")

				Expect(err).To(MatchError(ErrPermissionDenied))
				Expect(bindings.List(ctx, "payments")).NotTo(ContainElement(
					And(HaveField("RoleName", "project-administrator"), HaveField("UserName", "bob")),
				))
			},
			Entry("without a role in the project", nil),
			Entry("who may create bindings but not bind", &model.ProjectPermissions{CreateBindings: true}),
			Entry("who may bind but not create bindings", &model.ProjectPermissions{Bind: true}),
			Entry("who holds every permission but these two", &model.ProjectPermissions{
				CreateRoles:       true,
				Escalate:          true,
				CreateAssets:      true,
				UpdateAssetLabels: true,
			}),
		)

		It("returns ErrPermissionDenied to a user who may create bindings only in another project", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			_, err := projects.Create(ctx, storetest.AddUser(ctx, units, "bob"), "billing")
			Expect(err).NotTo(HaveOccurred())

			_, err = bindings.Create(ctx, alice, "billing", "project-administrator", "alice")

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied for a project that doesn't exist", func(ctx SpecContext) {
			_, err := bindings.Create(ctx, alice, "payments", "operator", "alice")

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied, not ErrRoleNotFound, to a user without the permissions", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")
			bob := storetest.AddUser(ctx, units, "bob")

			_, err := bindings.Create(ctx, bob, "payments", "auditor", "bob")

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied, not ErrUserNotFound, to a user without the permissions", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")
			bob := storetest.AddUser(ctx, units, "bob")

			_, err := bindings.Create(ctx, bob, "payments", "operator", "carol")

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrRoleNotFound for a role that the project doesn't have", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			_, err := bindings.Create(ctx, alice, "payments", "auditor", "alice")

			Expect(err).To(MatchError(model.ErrRoleNotFound))
		})

		It("returns ErrUserNotFound for a user that doesn't exist", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			_, err := bindings.Create(ctx, alice, "payments", "operator", "bob")

			Expect(err).To(MatchError(model.ErrUserNotFound))
		})
	})

	Describe("List", func() {
		It("returns the bindings of the project", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			binding, err := bindings.Create(ctx, alice, "payments", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			Expect(bindings.List(ctx, "payments")).To(ConsistOf(
				Equal(binding),
				And(HaveField("RoleName", "project-administrator"), HaveField("UserName", "alice")),
			))
		})

		It("returns ErrProjectNotFound for a project that doesn't exist", func(ctx SpecContext) {
			_, err := bindings.List(ctx, "payments")

			Expect(err).To(MatchError(model.ErrProjectNotFound))
		})
	})

	Describe("Delete", func() {
		It("removes the binding from the project", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			binding, err := bindings.Create(ctx, alice, "payments", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			err = bindings.Delete(ctx, alice, "payments", binding.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(bindings.List(ctx, "payments")).NotTo(ContainElement(binding))
		})

		It("lets a user whose only role has create bindings and bind delete the binding of another user", func(ctx SpecContext) {
			project := newProjectOfAliceWithOperator(ctx, "payments")
			bob := storetest.AddUser(ctx, units, "bob")
			storetest.AddBoundRole(ctx, units, project.ID, bob, "binder", model.ProjectPermissions{CreateBindings: true, Bind: true})

			binding, err := bindings.Create(ctx, alice, "payments", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			err = bindings.Delete(ctx, bob, "payments", binding.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(bindings.List(ctx, "payments")).NotTo(ContainElement(binding))
		})

		It("lets the creator of a project delete their own binding to the role project-administrator", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			listed, err := bindings.List(ctx, "payments")
			Expect(err).NotTo(HaveOccurred())
			Expect(listed).To(HaveExactElements(HaveField("RoleName", "project-administrator")))

			err = bindings.Delete(ctx, alice, "payments", listed[0].ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(bindings.List(ctx, "payments")).To(BeEmpty())
		})

		DescribeTable("returns ErrPermissionDenied and keeps the binding for a user who deletes their own binding",
			func(ctx SpecContext, heldPermissions model.ProjectPermissions) {
				project := newProjectOfAliceWithOperator(ctx, "payments")
				bob := storetest.AddUser(ctx, units, "bob")
				storetest.AddBoundRole(ctx, units, project.ID, bob, "held", heldPermissions)

				binding, err := bindings.Create(ctx, alice, "payments", "operator", "bob")
				Expect(err).NotTo(HaveOccurred())

				err = bindings.Delete(ctx, bob, "payments", binding.ID)

				Expect(err).To(MatchError(ErrPermissionDenied))
				Expect(bindings.List(ctx, "payments")).To(ContainElement(binding))
			},
			Entry("without a permission", model.ProjectPermissions{}),
			Entry("who may create bindings but not bind", model.ProjectPermissions{CreateBindings: true}),
			Entry("who may bind but not create bindings", model.ProjectPermissions{Bind: true}),
			Entry("who holds every permission but these two", model.ProjectPermissions{
				CreateRoles:       true,
				Escalate:          true,
				CreateAssets:      true,
				UpdateAssetLabels: true,
			}),
		)

		It("returns ErrPermissionDenied and keeps the binding for a user without a role in the project", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")
			bob := storetest.AddUser(ctx, units, "bob")

			binding, err := bindings.Create(ctx, alice, "payments", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			err = bindings.Delete(ctx, bob, "payments", binding.ID)

			Expect(err).To(MatchError(ErrPermissionDenied))
			Expect(bindings.List(ctx, "payments")).To(ContainElement(binding))
		})

		It("returns ErrPermissionDenied, not ErrBindingNotFound, to a user without the permissions", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")
			bob := storetest.AddUser(ctx, units, "bob")

			err := bindings.Delete(ctx, bob, "payments", model.BindingID{1})

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrPermissionDenied to a user who may delete bindings only in another project", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			billing, err := projects.Create(ctx, storetest.AddUser(ctx, units, "bob"), "billing")
			Expect(err).NotTo(HaveOccurred())

			listed, err := bindings.List(ctx, "billing")
			Expect(err).NotTo(HaveOccurred())
			Expect(listed).To(HaveLen(1))
			Expect(listed[0].ProjectID).To(Equal(billing.ID))

			err = bindings.Delete(ctx, alice, "billing", listed[0].ID)

			Expect(err).To(MatchError(ErrPermissionDenied))
			Expect(bindings.List(ctx, "billing")).To(HaveLen(1))
		})

		It("returns ErrPermissionDenied for a project that doesn't exist", func(ctx SpecContext) {
			err := bindings.Delete(ctx, alice, "payments", model.BindingID{1})

			Expect(err).To(MatchError(ErrPermissionDenied))
		})

		It("returns ErrBindingNotFound for an ID that no binding has", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")

			err := bindings.Delete(ctx, alice, "payments", model.BindingID{1})

			Expect(err).To(MatchError(model.ErrBindingNotFound))
		})

		It("returns ErrBindingNotFound for a binding of another project", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")
			newProjectOfAliceWithOperator(ctx, "billing")

			binding, err := bindings.Create(ctx, alice, "billing", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			err = bindings.Delete(ctx, alice, "payments", binding.ID)

			Expect(err).To(MatchError(model.ErrBindingNotFound))
		})

		It("keeps a binding that is asked for under another project", func(ctx SpecContext) {
			newProjectOfAliceWithOperator(ctx, "payments")
			newProjectOfAliceWithOperator(ctx, "billing")

			binding, err := bindings.Create(ctx, alice, "billing", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			_ = bindings.Delete(ctx, alice, "payments", binding.ID)

			Expect(bindings.List(ctx, "billing")).To(ContainElement(binding))
		})
	})
})
