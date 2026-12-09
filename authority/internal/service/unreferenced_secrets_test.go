//go:build integration

package service

import (
	"context"
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

var _ = Describe("UnreferencedSecrets", func() {
	const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

	var (
		assets  *Assets
		engine  *fakeEngine
		engines *secretengine.Engines
		lister  SecretReferenceLister
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)
		engine = &fakeEngine{values: map[secretengine.Reference][]byte{}}
		engines = secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
		assets = NewAssets(data.Projects(), data.Assets(), data, engines, "test-engine")
		lister = data.Assets()

		_, err := NewProjects(data.Projects(), data).Create(ctx, "payments")
		Expect(err).NotTo(HaveOccurred())
	})

	createSSH := func(ctx context.Context, name string) error {
		target := model.SSHTarget{Host: "bastion.example", Port: 22, HostKey: hostKey, UserName: "deploy"}
		secretInput := SSHSecretInput{Kind: model.SSHSecretKindPassword, Value: secret.NewBytes([]byte("the value"))}

		_, err := assets.CreateSSH(ctx, "payments", name, nil, target, secretInput)

		return err
	}

	Describe("Remove", func() {
		It("removes the value that a failed create left in the engine and keeps the value of an asset", func(ctx SpecContext) {
			Expect(createSSH(ctx, "bastion")).To(Succeed())
			Expect(createSSH(ctx, "bastion")).To(MatchError(model.ErrAssetNameTaken))

			removed, err := NewUnreferencedSecrets(lister, engines, "test-engine").Remove(ctx)

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(Equal(1))
			Expect(engine.values).To(Equal(map[secretengine.Reference][]byte{"reference-1": []byte("the value")}))
		})

		It("has the engine remove the values that it stored more than one hour before the list of references", func(ctx SpecContext) {
			listedAt := time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)

			_, err := NewUnreferencedSecrets(fakeLister{listedAt: listedAt}, engines, "test-engine").Remove(ctx)

			Expect(err).NotTo(HaveOccurred())
			Expect(engine.deletedStoredBefore).To(Equal([]time.Time{listedAt.Add(-time.Hour)}))
		})

		It("removes nothing when it can't list the references of the assets", func(ctx SpecContext) {
			Expect(createSSH(ctx, "bastion")).To(Succeed())

			errList := errors.New("the database is gone")

			_, err := NewUnreferencedSecrets(fakeLister{err: errList}, engines, "test-engine").Remove(ctx)

			Expect(err).To(MatchError(errList))
			Expect(engine.deletedStoredBefore).To(BeEmpty())
			Expect(engine.values).To(HaveLen(1))
		})

		It("removes nothing when an asset holds its secret in an engine that isn't set up", func(ctx SpecContext) {
			Expect(createSSH(ctx, "bastion")).To(Succeed())

			renamed := secretengine.NewEngines(map[string]secretengine.Engine{"renamed-engine": engine})

			_, err := NewUnreferencedSecrets(lister, renamed, "renamed-engine").Remove(ctx)

			Expect(err).To(MatchError(secretengine.ErrUnknownEngine))
			Expect(engine.deletedStoredBefore).To(BeEmpty())
			Expect(engine.values).To(HaveLen(1))
		})

		It("returns the error of an engine that can't remove values", func(ctx SpecContext) {
			engine.deleteStoredBeforeErr = errors.New("the engine is gone")

			_, err := NewUnreferencedSecrets(lister, engines, "test-engine").Remove(ctx)

			Expect(err).To(MatchError(engine.deleteStoredBeforeErr))
		})

		It("returns ErrUnknownEngine for an engine that isn't set up", func(ctx SpecContext) {
			_, err := NewUnreferencedSecrets(lister, engines, "another-engine").Remove(ctx)

			Expect(err).To(MatchError(secretengine.ErrUnknownEngine))
		})
	})
})

type fakeLister struct {
	listedAt time.Time
	err      error
}

func (f fakeLister) ListSecretReferences(context.Context) (map[string][]string, time.Time, error) {
	return nil, f.listedAt, f.err
}
