//go:build integration

package server

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/db"
	"github.com/phemera-dev/phemera/authority/internal/dbtest"
	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
)

var _ = Describe("DeleteUnreferencedSecrets", func() {
	It("deletes the value of an asset that was never stored from the Postgres engine, and keeps the value of an existing asset", func(ctx SpecContext) {
		url := dbtest.NewDatabase()
		Expect(MigrateDatabase(ctx, url)).To(Succeed())
		pool, err := db.Open(ctx, url)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(pool.Close)
		data := store.New(pool)
		alice := storetest.AddUser(ctx, data, "alice")
		_, err = service.NewProjects(data.Projects(), data).Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())

		authorizer := service.NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		assets := service.NewAssets(authorizer, data.Projects(), data.Assets(), data, newEngines(pool), builtInEngineName)
		target := service.SSHTargetInput{
			HostAddress: "bastion.example",
			Port:        22,
			HostKey:     "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0",
			UserName:    "deploy",
			Secret: service.SSHSecretInput{
				Kind:  model.SSHSecretKindPassword,
				Value: secret.NewBytes([]byte("the value")),
			},
		}
		existing, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target)
		Expect(err).NotTo(HaveOccurred())
		_, err = assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target)
		Expect(err).To(MatchError(model.ErrAssetNameTaken))
		Expect(engineReferences(ctx, url)).To(HaveLen(2))
		storetest.BackdateTrackedSecrets(ctx, pool, service.UnreferencedSecretMinAge+time.Minute)

		Expect(DeleteUnreferencedSecrets(ctx, url)).To(Succeed())

		Expect(engineReferences(ctx, url)).To(ConsistOf(existing.SSH.Secret.Reference))
	})

	It("fails for a database whose schema is too old", func(ctx SpecContext) {
		err := DeleteUnreferencedSecrets(ctx, dbtest.NewDatabase())

		Expect(err).To(MatchError(db.ErrSchemaTooOld))
	})
})

func engineReferences(ctx context.Context, url string) []string {
	GinkgoHelper()

	rows, err := dbtest.Connect(ctx, url).Query(ctx, "SELECT id::text FROM secret_engine.secrets")
	Expect(err).NotTo(HaveOccurred())

	references := []string{}

	for rows.Next() {
		var reference string
		Expect(rows.Scan(&reference)).To(Succeed())
		references = append(references, reference)
	}

	Expect(rows.Err()).NotTo(HaveOccurred())

	return references
}
