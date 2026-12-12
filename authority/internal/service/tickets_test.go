//go:build integration

package service

import (
	"github.com/The127/go-clock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
	"github.com/phemera-dev/phemera/internal/secretengine/enginetest"
)

var _ = Describe("Tickets", func() {
	var (
		tickets *Tickets
		alice   model.UserID
		asset   *model.Asset
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)
		tickets = NewTickets(data, clock.NewSystemClock())
		alice = storetest.AddUser(ctx, data, "alice")

		_, err := NewProjects(data.Projects(), data).Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())

		engines := secretengine.NewEngines(map[string]secretengine.Engine{
			"test-engine": &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}},
		})
		assets := NewAssets(NewAuthorizer(data.Projects(), data.Roles()), data.Projects(), data.Assets(), data, engines, "test-engine")

		asset, err = assets.CreateSSH(ctx, alice, "payments", "bastion", nil, model.SSHTarget{
			Host:     "bastion.example",
			Port:     22,
			HostKey:  "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0",
			UserName: "deploy",
		}, SSHSecretInput{Kind: model.SSHSecretKindPassword, Value: secret.NewBytes([]byte("the value"))})
		Expect(err).NotTo(HaveOccurred())
	})

	Describe("Create", func() {
		It("returns a ticket for the user and the asset, with a new ID on every call", func(ctx SpecContext) {
			first, err := tickets.Create(ctx, alice, asset.ID)
			Expect(err).NotTo(HaveOccurred())

			second, err := tickets.Create(ctx, alice, asset.ID)

			Expect(err).NotTo(HaveOccurred())
			Expect(first.UserID).To(Equal(alice))
			Expect(first.AssetID).To(Equal(asset.ID))
			Expect(first.ID).NotTo(BeZero())
			Expect(second.ID).NotTo(BeZero())
			Expect(second.ID).NotTo(Equal(first.ID))
		})

		It("returns ErrAssetNotFound for an asset that doesn't exist", func(ctx SpecContext) {
			_, err := tickets.Create(ctx, alice, model.AssetID{1})

			Expect(err).To(MatchError(model.ErrAssetNotFound))
		})
	})
})
