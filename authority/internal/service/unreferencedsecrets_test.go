//go:build integration

package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
	"github.com/phemera-dev/phemera/internal/secretengine/enginetest"
)

var _ = Describe("UnreferencedSecrets", func() {
	const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

	var (
		pool    *pgxpool.Pool
		data    *store.Store
		engine  *enginetest.FakeEngine
		assets  *Assets
		secrets *UnreferencedSecrets
		alice   model.UserID
		target  model.SSHTarget
		input   SSHSecretInput
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = storetest.New(ctx)
		engine = &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}}
		engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
		authorizer := NewAuthorizer(data.Projects(), data.Roles(), data.Assets())
		assets = NewAssets(authorizer, data.Projects(), data.Assets(), data, engines, "test-engine")
		secrets = NewUnreferencedSecrets(data.UnreferencedSecrets(), engines)
		alice = storetest.AddUser(ctx, data, "alice")
		target = model.SSHTarget{Host: "bastion.example", Port: 22, HostKey: hostKey, UserName: "deploy"}
		input = SSHSecretInput{Kind: model.SSHSecretKindPassword, Value: secret.NewBytes([]byte("the value"))}

		_, err := NewProjects(data.Projects(), data).Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())
	})

	// createOrphan stores a value whose asset is never added, because the
	// name is taken.
	createOrphan := func(ctx SpecContext) (existing *model.Asset) {
		GinkgoHelper()

		existing, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, input)
		Expect(err).NotTo(HaveOccurred())

		_, err = assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, input)
		Expect(err).To(MatchError(model.ErrAssetNameTaken))
		Expect(engine.Values).To(HaveLen(2))

		return existing
	}

	It("deletes a value whose asset was never stored, more than an hour later, and keeps the value of an existing asset", func(ctx SpecContext) {
		existing := createOrphan(ctx)
		storetest.BackdateTrackedSecrets(ctx, pool, UnreferencedSecretMinAge+time.Minute)

		result, err := secrets.DeleteUnreferenced(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Deleted).To(HaveExactElements(HaveField("EngineName", "test-engine")))
		Expect(result.Failed).To(BeEmpty())
		Expect(engine.Values).To(HaveKey(secretengine.Reference(existing.SSH.Secret.Reference)))
		Expect(engine.Values).To(HaveLen(1))
		Expect(storetest.TrackedSecrets(ctx, pool)).To(ConsistOf(
			storetest.TrackedSecret{EngineName: "test-engine", Reference: existing.SSH.Secret.Reference, Referenced: true},
		))
	})

	It("keeps a value that nothing refers to yet if it was stored less than an hour ago", func(ctx SpecContext) {
		createOrphan(ctx)
		storetest.BackdateTrackedSecrets(ctx, pool, UnreferencedSecretMinAge-time.Minute)

		result, err := secrets.DeleteUnreferenced(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Deleted).To(BeEmpty())
		Expect(engine.Values).To(HaveLen(2))
		Expect(storetest.TrackedSecrets(ctx, pool)).To(HaveLen(2))
	})

	It("deletes the tracking row of a value that never reached the engine", func(ctx SpecContext) {
		engine.StoreErr = errors.New("the engine failed")
		_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, input)
		Expect(err).To(HaveOccurred())
		storetest.BackdateTrackedSecrets(ctx, pool, 2*UnreferencedSecretMinAge)

		result, err := secrets.DeleteUnreferenced(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Deleted).To(HaveLen(1))
		Expect(storetest.TrackedSecrets(ctx, pool)).To(BeEmpty())
	})

	It("keeps the value and its tracking row if the engine fails to delete it, and reports it", func(ctx SpecContext) {
		createOrphan(ctx)
		storetest.BackdateTrackedSecrets(ctx, pool, 2*UnreferencedSecretMinAge)

		failure := errors.New("the engine failed")
		engine.DeleteErr = failure

		result, err := secrets.DeleteUnreferenced(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Deleted).To(BeEmpty())
		Expect(result.Failed).To(HaveExactElements(HaveField("Err", MatchError(failure))))
		Expect(engine.Values).To(HaveLen(2))
		Expect(storetest.TrackedSecrets(ctx, pool)).To(HaveLen(2))
	})

	It("skips and reports a tracking row whose engine isn't set up", func(ctx SpecContext) {
		unit := data.NewUnit()
		unit.StoredSecrets().Add(&model.StoredSecret{EngineName: "removed-engine", Reference: "reference"})
		Expect(unit.Commit(ctx)).To(Succeed())
		storetest.BackdateTrackedSecrets(ctx, pool, 2*UnreferencedSecretMinAge)

		result, err := secrets.DeleteUnreferenced(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.UnknownEngine).To(HaveExactElements(
			And(HaveField("EngineName", "removed-engine"), HaveField("Reference", "reference")),
		))
		Expect(storetest.TrackedSecrets(ctx, pool)).To(HaveLen(1))
	})

	It("deletes more tracking rows than it reads at once", func(ctx SpecContext) {
		count := unreferencedSecretsPerList*2 + 1
		unit := data.NewUnit()

		for i := range count {
			unit.StoredSecrets().Add(&model.StoredSecret{EngineName: "test-engine", Reference: fmt.Sprintf("reference-%d", i)})
		}

		Expect(unit.Commit(ctx)).To(Succeed())
		storetest.BackdateTrackedSecrets(ctx, pool, 2*UnreferencedSecretMinAge)

		result, err := secrets.DeleteUnreferenced(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(result.Deleted).To(HaveLen(count))
		Expect(storetest.TrackedSecrets(ctx, pool)).To(BeEmpty())
	})
})
