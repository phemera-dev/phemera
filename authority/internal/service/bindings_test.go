//go:build integration

package service

import (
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
		carol    model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)
		units = data
		projects = NewProjects(data.Projects(), data)
		roles = NewRoles(data.Projects(), data.Roles(), data)
		bindings = NewBindings(data.Projects(), data.Roles(), data.Users(), data.Bindings(), data)
		carol = storetest.AddUser(ctx, data, "carol")
	})

	Describe("Create", func() {
		It("returns the new binding with the stored names of its role and user", func(ctx SpecContext) {
			project, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())
			storetest.AddUser(ctx, units, "alice")

			binding, err := bindings.Create(ctx, "payments", "operator", "Alice")

			Expect(err).NotTo(HaveOccurred())
			Expect(binding.ID).NotTo(BeZero())
			Expect(binding.ProjectID).To(Equal(project.ID))
			Expect(binding.RoleName).To(Equal("operator"))
			Expect(binding.UserName).To(Equal("alice"))
		})

		It("returns ErrProjectNotFound for a project that doesn't exist", func(ctx SpecContext) {
			storetest.AddUser(ctx, units, "alice")

			_, err := bindings.Create(ctx, "payments", "operator", "alice")

			Expect(err).To(MatchError(model.ErrProjectNotFound))
		})

		It("returns ErrRoleNotFound for a role that the project doesn't have", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			storetest.AddUser(ctx, units, "alice")

			_, err = bindings.Create(ctx, "payments", "operator", "alice")

			Expect(err).To(MatchError(model.ErrRoleNotFound))
		})

		It("returns ErrUserNotFound for a user that doesn't exist", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())
			storetest.AddUser(ctx, units, "alice")

			_, err = bindings.Create(ctx, "payments", "operator", "bob")

			Expect(err).To(MatchError(model.ErrUserNotFound))
		})
	})

	Describe("List", func() {
		It("returns the bindings of the project", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())
			storetest.AddUser(ctx, units, "alice")
			binding, err := bindings.Create(ctx, "payments", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			Expect(bindings.List(ctx, "payments")).To(ConsistOf(
				Equal(binding),
				And(HaveField("RoleName", "project-administrator"), HaveField("UserName", "carol")),
			))
		})

		It("returns ErrProjectNotFound for a project that doesn't exist", func(ctx SpecContext) {
			_, err := bindings.List(ctx, "payments")

			Expect(err).To(MatchError(model.ErrProjectNotFound))
		})
	})

	Describe("Delete", func() {
		It("removes the binding from the project", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			_, err = roles.Create(ctx, "payments", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())
			storetest.AddUser(ctx, units, "alice")
			binding, err := bindings.Create(ctx, "payments", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			err = bindings.Delete(ctx, "payments", binding.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(bindings.List(ctx, "payments")).NotTo(ContainElement(binding))
		})

		It("returns ErrProjectNotFound for a project that doesn't exist", func(ctx SpecContext) {
			err := bindings.Delete(ctx, "payments", model.BindingID{1})

			Expect(err).To(MatchError(model.ErrProjectNotFound))
		})

		It("returns ErrBindingNotFound for an ID that no binding has", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())

			err = bindings.Delete(ctx, "payments", model.BindingID{1})

			Expect(err).To(MatchError(model.ErrBindingNotFound))
		})

		It("returns ErrBindingNotFound for a binding of another project", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			_, err = projects.Create(ctx, carol, "billing")
			Expect(err).NotTo(HaveOccurred())
			_, err = roles.Create(ctx, "billing", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())
			storetest.AddUser(ctx, units, "alice")
			binding, err := bindings.Create(ctx, "billing", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			err = bindings.Delete(ctx, "payments", binding.ID)

			Expect(err).To(MatchError(model.ErrBindingNotFound))
		})

		It("keeps a binding that is asked for under another project", func(ctx SpecContext) {
			_, err := projects.Create(ctx, carol, "payments")
			Expect(err).NotTo(HaveOccurred())
			_, err = projects.Create(ctx, carol, "billing")
			Expect(err).NotTo(HaveOccurred())
			_, err = roles.Create(ctx, "billing", "operator", model.ProjectPermissions{}, nil)
			Expect(err).NotTo(HaveOccurred())
			storetest.AddUser(ctx, units, "alice")
			binding, err := bindings.Create(ctx, "billing", "operator", "alice")
			Expect(err).NotTo(HaveOccurred())

			_ = bindings.Delete(ctx, "payments", binding.ID)

			Expect(bindings.List(ctx, "billing")).To(ContainElement(binding))
		})
	})
})
