//go:build integration

package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

var _ = Describe("RoleReadWriter", func() {
	var (
		pool *pgxpool.Pool
		data *Store
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = newStore(ctx)
	})

	DescribeTable("stores a role at Commit",
		func(ctx SpecContext, permissions model.ProjectPermissions) {
			addProject(ctx, data, model.ProjectID{1}, "payments")

			role := &model.Role{
				ID:          model.RoleID{2},
				ProjectID:   model.ProjectID{1},
				Name:        "operator",
				Permissions: permissions,
			}

			unit := data.NewUnit()
			unit.Roles().Add(role)
			Expect(count(ctx, pool, "roles")).To(Equal(0))

			Expect(unit.Commit(ctx)).To(Succeed())
			Expect(storedRole(ctx, pool, role.ID)).To(Equal(role))
		},
		Entry("that may create roles", model.ProjectPermissions{CreateRoles: true}),
		Entry("that may escalate", model.ProjectPermissions{Escalate: true}),
		Entry("that may create bindings", model.ProjectPermissions{CreateBindings: true}),
		Entry("that may bind", model.ProjectPermissions{Bind: true}),
		Entry("that may create assets", model.ProjectPermissions{CreateAssets: true}),
		Entry("that may change asset labels", model.ProjectPermissions{UpdateAssetLabels: true}),
	)

	It("writes the asset rules as a JSON array into the asset_rules column", func(ctx SpecContext) {
		addProject(ctx, data, model.ProjectID{1}, "payments")

		unit := data.NewUnit()
		unit.Roles().Add(&model.Role{
			ID:        model.RoleID{2},
			ProjectID: model.ProjectID{1},
			Name:      "operator",
			AssetRules: []model.AssetRule{
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod", "team": "payments"}}},
				{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"canary": ""}}},
			},
		})

		Expect(unit.Commit(ctx)).To(Succeed())
		Expect(storedAssetRules(ctx, pool, model.RoleID{2})).To(MatchJSON(`[
			{"label_selector": {"match_labels": {"env": "prod", "team": "payments"}}},
			{"label_selector": {"match_labels": {"canary": ""}}}
		]`))
	})

	DescribeTable("writes an asset rule with an empty label selector as a rule with no labels to match",
		func(ctx SpecContext, emptyLabelSelector *model.LabelSelector) {
			addProject(ctx, data, model.ProjectID{1}, "payments")

			unit := data.NewUnit()
			unit.Roles().Add(&model.Role{
				ID:         model.RoleID{2},
				ProjectID:  model.ProjectID{1},
				Name:       "operator",
				AssetRules: []model.AssetRule{{LabelSelector: emptyLabelSelector}},
			})

			Expect(unit.Commit(ctx)).To(Succeed())
			Expect(storedAssetRules(ctx, pool, model.RoleID{2})).To(MatchJSON(`[{"label_selector": {"match_labels": {}}}]`))
		},
		Entry("whose labels are nil", &model.LabelSelector{}),
		Entry("whose labels are an empty map", &model.LabelSelector{MatchLabels: map[string]string{}}),
	)

	It("writes a role without asset rules as an empty JSON array", func(ctx SpecContext) {
		addProject(ctx, data, model.ProjectID{1}, "payments")

		unit := data.NewUnit()
		unit.Roles().Add(&model.Role{ID: model.RoleID{2}, ProjectID: model.ProjectID{1}, Name: "operator"})

		Expect(unit.Commit(ctx)).To(Succeed())
		Expect(storedAssetRules(ctx, pool, model.RoleID{2})).To(MatchJSON(`[]`))
	})

	DescribeTable("stores nothing at Commit for a role with an asset rule that has no label selector",
		func(ctx SpecContext, assetRules []model.AssetRule) {
			addProject(ctx, data, model.ProjectID{1}, "payments")

			unit := data.NewUnit()
			unit.Roles().Add(&model.Role{ID: model.RoleID{2}, ProjectID: model.ProjectID{1}, Name: "operator", AssetRules: assetRules})

			Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("an asset rule needs a label selector")))
			Expect(count(ctx, pool, "roles")).To(Equal(0))
		},
		Entry("as its only rule", []model.AssetRule{{}}),
		Entry("after a rule that has one", []model.AssetRule{
			{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
			{},
		}),
	)

	DescribeTable("the asset_rules column refuses a value that is no JSON array",
		func(ctx SpecContext, assetRules *string) {
			addProject(ctx, data, model.ProjectID{1}, "payments")

			_, err := pool.Exec(ctx,
				`INSERT INTO roles (id, project_id, name, create_roles, escalate, create_bindings, bind, create_assets, update_asset_labels, asset_rules)
				 VALUES ($1, $2, 'operator', false, false, false, false, false, false, $3)`,
				databaseID(model.RoleID{2}), databaseID(model.ProjectID{1}), assetRules,
			)

			Expect(err).To(HaveOccurred())
			Expect(count(ctx, pool, "roles")).To(Equal(0))
		},
		Entry("no value", nil),
		Entry("a JSON null", new("null")),
		Entry("a JSON object", new(`{"label_selector": {"match_labels": {}}}`)),
	)

	It("returns ErrRoleNameTaken at Commit for a name that differs only in letter case in the same project", func(ctx SpecContext) {
		addProject(ctx, data, model.ProjectID{1}, "payments")
		addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "operator")

		unit := data.NewUnit()
		unit.Roles().Add(&model.Role{ID: model.RoleID{3}, ProjectID: model.ProjectID{1}, Name: "Operator"})

		Expect(unit.Commit(ctx)).To(MatchError(model.ErrRoleNameTaken))
	})

	It("stores a role with a name that a role of another project has", func(ctx SpecContext) {
		addProject(ctx, data, model.ProjectID{1}, "payments")
		addProject(ctx, data, model.ProjectID{2}, "search")
		addRole(ctx, data, model.RoleID{3}, model.ProjectID{1}, "operator")

		unit := data.NewUnit()
		unit.Roles().Add(&model.Role{ID: model.RoleID{4}, ProjectID: model.ProjectID{2}, Name: "operator"})

		Expect(unit.Commit(ctx)).To(Succeed())
	})

	It("doesn't call the name taken at Commit when another role has the ID", func(ctx SpecContext) {
		addProject(ctx, data, model.ProjectID{1}, "payments")
		addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "operator")

		unit := data.NewUnit()
		unit.Roles().Add(&model.Role{ID: model.RoleID{2}, ProjectID: model.ProjectID{1}, Name: "auditor"})

		err := unit.Commit(ctx)

		Expect(err).To(HaveOccurred())
		Expect(err).NotTo(MatchError(model.ErrRoleNameTaken))
	})

	It("returns ErrProjectNotFound at Commit for a project that doesn't exist", func(ctx SpecContext) {
		unit := data.NewUnit()
		unit.Roles().Add(&model.Role{ID: model.RoleID{1}, ProjectID: model.ProjectID{2}, Name: "operator"})

		Expect(unit.Commit(ctx)).To(MatchError(model.ErrProjectNotFound))
	})
})

var _ = Describe("RoleReader", func() {
	var (
		pool *pgxpool.Pool
		data *Store
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = newStore(ctx)
		addProject(ctx, data, model.ProjectID{1}, "payments")
	})

	Describe("FindByProjectIDAndName", func() {
		It("returns the role of the project with the name, ignoring letter case", func(ctx SpecContext) {
			role := &model.Role{
				ID:        model.RoleID{2},
				ProjectID: model.ProjectID{1},
				Name:      "operator",
				Permissions: model.ProjectPermissions{
					CreateRoles:       true,
					Escalate:          true,
					CreateBindings:    true,
					Bind:              true,
					CreateAssets:      true,
					UpdateAssetLabels: true,
				},
				AssetRules: []model.AssetRule{
					{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
					{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}},
				},
			}

			unit := data.NewUnit()
			unit.Roles().Add(role)
			Expect(unit.Commit(ctx)).To(Succeed())

			Expect(data.Roles().FindByProjectIDAndName(ctx, model.ProjectID{1}, "Operator")).To(Equal(role))
		})

		It("returns a role that was stored without asset rules with no asset rules", func(ctx SpecContext) {
			addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "operator")

			role, err := data.Roles().FindByProjectIDAndName(ctx, model.ProjectID{1}, "operator")

			Expect(err).NotTo(HaveOccurred())
			Expect(role.AssetRules).To(BeEmpty())
		})

		DescribeTable("fails to read a role whose stored asset rules hold",
			func(ctx SpecContext, assetRules string, message string) {
				_, err := pool.Exec(ctx,
					`INSERT INTO roles (id, project_id, name, create_roles, escalate, create_bindings, bind, create_assets, update_asset_labels, asset_rules)
					 VALUES ($1, $2, 'operator', false, false, false, false, false, false, $3)`,
					databaseID(model.RoleID{2}), databaseID(model.ProjectID{1}), assetRules,
				)
				Expect(err).NotTo(HaveOccurred())

				_, err = data.Roles().FindByProjectIDAndName(ctx, model.ProjectID{1}, "operator")

				Expect(err).To(MatchError(ContainSubstring(message)))
			},
			Entry("a rule without a label selector", `[{}]`, "an asset rule needs a label selector"),
			Entry("a rule without a label selector after one that has it",
				`[{"label_selector": {"match_labels": {}}}, {}]`, "an asset rule needs a label selector"),
			Entry("a label selector without labels to match", `[{"label_selector": {}}]`, "a stored label selector needs the key match_labels"),
			Entry("a label selector with a key that this version doesn't know",
				`[{"label_selector": {"match_labels": {}, "match_expressions": []}}]`, `unknown field "match_expressions"`),
		)

		It("returns ErrRoleNotFound for a name that no role of the project has", func(ctx SpecContext) {
			addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "operator")

			_, err := data.Roles().FindByProjectIDAndName(ctx, model.ProjectID{1}, "auditor")

			Expect(err).To(MatchError(model.ErrRoleNotFound))
		})

		It("returns ErrRoleNotFound for a name that only a role of another project has", func(ctx SpecContext) {
			addProject(ctx, data, model.ProjectID{2}, "search")
			addRole(ctx, data, model.RoleID{3}, model.ProjectID{2}, "operator")

			_, err := data.Roles().FindByProjectIDAndName(ctx, model.ProjectID{1}, "operator")

			Expect(err).To(MatchError(model.ErrRoleNotFound))
		})
	})

	Describe("ListForProjectID", func() {
		It("returns the roles of the project with their permissions and asset rules", func(ctx SpecContext) {
			role := &model.Role{
				ID:        model.RoleID{2},
				ProjectID: model.ProjectID{1},
				Name:      "operator",
				Permissions: model.ProjectPermissions{
					CreateRoles:       true,
					Escalate:          true,
					CreateBindings:    true,
					Bind:              true,
					CreateAssets:      true,
					UpdateAssetLabels: true,
				},
				AssetRules: []model.AssetRule{
					{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
					{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{}}},
				},
			}

			unit := data.NewUnit()
			unit.Roles().Add(role)
			Expect(unit.Commit(ctx)).To(Succeed())

			Expect(data.Roles().ListForProjectID(ctx, model.ProjectID{1})).To(Equal([]*model.Role{role}))
		})

		It("leaves out the roles of other projects", func(ctx SpecContext) {
			addProject(ctx, data, model.ProjectID{2}, "search")
			addRole(ctx, data, model.RoleID{3}, model.ProjectID{2}, "operator")

			Expect(data.Roles().ListForProjectID(ctx, model.ProjectID{1})).To(BeEmpty())
		})

		It("orders by the name, ignoring letter case", func(ctx SpecContext) {
			addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "viewer")
			addRole(ctx, data, model.RoleID{3}, model.ProjectID{1}, "Operator")
			addRole(ctx, data, model.RoleID{4}, model.ProjectID{1}, "auditor")

			roles, err := data.Roles().ListForProjectID(ctx, model.ProjectID{1})

			Expect(err).NotTo(HaveOccurred())
			Expect(roles).To(HaveExactElements(
				HaveField("Name", "auditor"),
				HaveField("Name", "Operator"),
				HaveField("Name", "viewer"),
			))
		})

		It("fails if a role's stored asset rules hold a key that this version doesn't know", func(ctx SpecContext) {
			addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "auditor")

			_, err := pool.Exec(ctx,
				`INSERT INTO roles (id, project_id, name, create_roles, escalate, create_bindings, bind, create_assets, update_asset_labels, asset_rules)
				 VALUES ($1, $2, 'operator', false, false, false, false, false, false, $3)`,
				databaseID(model.RoleID{3}), databaseID(model.ProjectID{1}),
				`[{"label_selector": {"match_labels": {}, "match_expressions": []}}]`,
			)
			Expect(err).NotTo(HaveOccurred())

			_, err = data.Roles().ListForProjectID(ctx, model.ProjectID{1})

			Expect(err).To(MatchError(ContainSubstring(`unknown field "match_expressions"`)))
		})
	})

	Describe("ListForProjectIDAndUserID", func() {
		var alice *model.User

		BeforeEach(func(ctx SpecContext) {
			alice = addUser(ctx, data, "alice")
		})

		It("returns the roles that bindings give the user in the project, with their permissions and asset rules", func(ctx SpecContext) {
			role := &model.Role{
				ID:          model.RoleID{2},
				ProjectID:   model.ProjectID{1},
				Name:        "operator",
				Permissions: model.ProjectPermissions{CreateRoles: true, Bind: true, CreateAssets: true},
				AssetRules: []model.AssetRule{
					{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
				},
			}

			unit := data.NewUnit()
			unit.Roles().Add(role)
			Expect(unit.Commit(ctx)).To(Succeed())
			addRole(ctx, data, model.RoleID{3}, model.ProjectID{1}, "auditor")
			addBinding(ctx, data, model.BindingID{4}, model.ProjectID{1}, model.RoleID{2}, alice.ID)
			addBinding(ctx, data, model.BindingID{5}, model.ProjectID{1}, model.RoleID{3}, alice.ID)

			roles, err := data.Roles().ListForProjectIDAndUserID(ctx, model.ProjectID{1}, alice.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(roles).To(HaveExactElements(HaveField("Name", "auditor"), Equal(role)))
		})

		It("leaves out a role of the project that no binding gives the user", func(ctx SpecContext) {
			addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "operator")

			Expect(data.Roles().ListForProjectIDAndUserID(ctx, model.ProjectID{1}, alice.ID)).To(BeEmpty())
		})

		It("leaves out a role that a binding gives another user", func(ctx SpecContext) {
			bob := addUser(ctx, data, "bob")
			addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "operator")
			addBinding(ctx, data, model.BindingID{3}, model.ProjectID{1}, model.RoleID{2}, bob.ID)

			Expect(data.Roles().ListForProjectIDAndUserID(ctx, model.ProjectID{1}, alice.ID)).To(BeEmpty())
		})

		It("leaves out a role that a binding gives the user in another project", func(ctx SpecContext) {
			addProject(ctx, data, model.ProjectID{2}, "search")
			addRole(ctx, data, model.RoleID{3}, model.ProjectID{2}, "operator")
			addBinding(ctx, data, model.BindingID{4}, model.ProjectID{2}, model.RoleID{3}, alice.ID)

			Expect(data.Roles().ListForProjectIDAndUserID(ctx, model.ProjectID{1}, alice.ID)).To(BeEmpty())
		})

		It("no longer returns a role after its binding is removed", func(ctx SpecContext) {
			addRole(ctx, data, model.RoleID{2}, model.ProjectID{1}, "operator")
			addBinding(ctx, data, model.BindingID{3}, model.ProjectID{1}, model.RoleID{2}, alice.ID)

			unit := data.NewUnit()
			unit.Bindings().Remove(&model.Binding{ID: model.BindingID{3}})
			Expect(unit.Commit(ctx)).To(Succeed())

			Expect(data.Roles().ListForProjectIDAndUserID(ctx, model.ProjectID{1}, alice.ID)).To(BeEmpty())
		})
	})
})

func addRole(ctx SpecContext, data *Store, id model.RoleID, projectID model.ProjectID, name string) {
	GinkgoHelper()

	unit := data.NewUnit()
	unit.Roles().Add(&model.Role{ID: id, ProjectID: projectID, Name: name})
	Expect(unit.Commit(ctx)).To(Succeed())
}

func storedAssetRules(ctx context.Context, pool *pgxpool.Pool, id model.RoleID) string {
	GinkgoHelper()

	var assetRules string

	Expect(pool.QueryRow(ctx, "SELECT asset_rules FROM roles WHERE id = $1", databaseID(id)).Scan(&assetRules)).To(Succeed())

	return assetRules
}

// storedRole reads the row with SQL, because the store reads roles only by name.
func storedRole(ctx context.Context, pool *pgxpool.Pool, id model.RoleID) *model.Role {
	GinkgoHelper()

	var projectID pgtype.UUID

	role := &model.Role{ID: id}

	Expect(pool.QueryRow(ctx,
		`SELECT project_id, name, create_roles, escalate, create_bindings, bind, create_assets, update_asset_labels
		 FROM roles WHERE id = $1`,
		databaseID(id),
	).Scan(
		&projectID,
		&role.Name,
		&role.Permissions.CreateRoles,
		&role.Permissions.Escalate,
		&role.Permissions.CreateBindings,
		&role.Permissions.Bind,
		&role.Permissions.CreateAssets,
		&role.Permissions.UpdateAssetLabels,
	)).To(Succeed())

	role.ProjectID = model.ProjectID(projectID.Bytes)

	return role
}
