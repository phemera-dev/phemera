//go:build integration

// Package storetest gives Ginkgo specs a store on an empty Postgres database
// of their own.
package storetest

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/db"
	"github.com/phemera-dev/phemera/authority/internal/dbtest"
	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/store"
)

// New returns a store on an empty, migrated database, and the pool the store
// uses. It closes the pool and drops the database when the spec ends.
func New(ctx context.Context) (*pgxpool.Pool, *store.Store) {
	GinkgoHelper()

	pool, err := db.Open(ctx, dbtest.NewDatabase())
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(pool.Close)
	Expect(db.Migrate(ctx, pool)).To(Succeed())

	return pool, store.New(pool)
}

// AddUser stores a user without a password and returns its ID.
func AddUser(ctx context.Context, units model.UnitFactory, name string) model.UserID {
	GinkgoHelper()

	id, err := model.NewUserID()
	Expect(err).NotTo(HaveOccurred())

	unit := units.NewUnit()
	unit.Users().Add(&model.User{ID: id, Name: name})
	Expect(unit.Commit(ctx)).To(Succeed())

	return id
}

// AddBoundRole stores a role with the name and the permissions in the
// project, and a binding that gives the role to the user.
func AddBoundRole(
	ctx context.Context,
	units model.UnitFactory,
	projectID model.ProjectID,
	userID model.UserID,
	roleName string,
	permissions model.ProjectPermissions,
) {
	GinkgoHelper()

	addBoundRole(ctx, units, userID, &model.Role{ProjectID: projectID, Name: roleName, Permissions: permissions})
}

// AddBoundAssetRole stores a role with the name in the project, and a
// binding that gives the role to the user. The role has no permissions and
// one asset rule for each element of matchLabels, which selects the assets
// with these labels. An empty element selects every asset of the project.
func AddBoundAssetRole(
	ctx context.Context,
	units model.UnitFactory,
	projectID model.ProjectID,
	userID model.UserID,
	roleName string,
	matchLabels ...map[string]string,
) {
	GinkgoHelper()

	assetRules := make([]model.AssetRule, 0, len(matchLabels))
	for _, labels := range matchLabels {
		assetRules = append(assetRules, model.AssetRule{LabelSelector: &model.LabelSelector{MatchLabels: labels}})
	}

	addBoundRole(ctx, units, userID, &model.Role{ProjectID: projectID, Name: roleName, AssetRules: assetRules})
}

func addBoundRole(ctx context.Context, units model.UnitFactory, userID model.UserID, role *model.Role) {
	GinkgoHelper()

	var err error

	role.ID, err = model.NewRoleID()
	Expect(err).NotTo(HaveOccurred())

	bindingID, err := model.NewBindingID()
	Expect(err).NotTo(HaveOccurred())

	unit := units.NewUnit()
	unit.Roles().Add(role)
	unit.Bindings().Add(&model.Binding{ID: bindingID, ProjectID: role.ProjectID, RoleID: role.ID, UserID: userID})
	Expect(unit.Commit(ctx)).To(Succeed())
}

// AddSSHAsset stores an SSH asset with the name and the labels in the
// project and returns it. No secret engine holds the secret that it names.
func AddSSHAsset(
	ctx context.Context,
	units model.UnitFactory,
	projectID model.ProjectID,
	assetName string,
	labels map[string]string,
) *model.Asset {
	GinkgoHelper()

	assetID, err := model.NewAssetID()
	Expect(err).NotTo(HaveOccurred())

	if labels == nil {
		labels = map[string]string{}
	}

	asset := &model.Asset{
		ID:        assetID,
		ProjectID: projectID,
		Name:      assetName,
		Kind:      model.AssetKindSSH,
		Labels:    labels,
		SSH: &model.SSHTarget{
			Host:     "bastion.example",
			Port:     22,
			HostKey:  "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0",
			UserName: "deploy",
			Secret: model.StoredSSHSecret{
				EngineName: "test-engine",
				Reference:  "reference-of-" + assetID.String(),
				Kind:       model.SSHSecretKindPassword,
			},
		},
	}

	unit := units.NewUnit()
	unit.Assets().Add(asset)
	Expect(unit.Commit(ctx)).To(Succeed())

	return asset
}

// TrackedSecret is the tracking row of a stored secret, as the specs see it.
type TrackedSecret struct {
	EngineName string
	Reference  string
	Referenced bool
}

// TrackedSecrets returns every tracking row of a stored secret in the
// database of pool.
func TrackedSecrets(ctx context.Context, pool *pgxpool.Pool) []TrackedSecret {
	GinkgoHelper()

	rows, err := pool.Query(ctx, "SELECT engine_name, reference, referenced FROM stored_secrets")
	Expect(err).NotTo(HaveOccurred())

	tracked, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TrackedSecret])
	Expect(err).NotTo(HaveOccurred())

	return tracked
}

// BackdateTrackedSecrets moves the time every tracking row was written back
// by age, as if they were stored that long ago.
func BackdateTrackedSecrets(ctx context.Context, pool *pgxpool.Pool, age time.Duration) {
	GinkgoHelper()

	_, err := pool.Exec(ctx, "UPDATE stored_secrets SET written_at = written_at - $1::interval", age)
	Expect(err).NotTo(HaveOccurred())
}
