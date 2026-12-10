//go:build integration

package service

import (
	"context"
	"crypto/ed25519"
	"encoding/pem"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"golang.org/x/crypto/ssh"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/sshkey"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

var _ = Describe("Assets", func() {
	const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

	var (
		units       model.UnitFactory
		projects    *Projects
		assets      *Assets
		engine      *fakeEngine
		target      model.SSHTarget
		secretInput SSHSecretInput
		alice       model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		_, data := storetest.New(ctx)
		units = data
		projects = NewProjects(data.Projects(), data)
		engine = &fakeEngine{values: map[secretengine.Reference][]byte{}}
		engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": engine})
		authorizer := NewAuthorizer(data.Projects(), data.Roles())
		assets = NewAssets(authorizer, data.Projects(), data.Assets(), data, engines, "test-engine")
		alice = storetest.AddUser(ctx, data, "alice")
		target = model.SSHTarget{Host: "bastion.example", Port: 22, HostKey: hostKey, UserName: "deploy"}
		secretInput = SSHSecretInput{
			Kind:  model.SSHSecretKindPassword,
			Value: secret.NewBytes([]byte("the value")),
		}
	})

	newPaymentsOfAlice := func(ctx context.Context) *model.Project {
		GinkgoHelper()

		project, err := projects.Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())

		return project
	}

	Describe("CreateSSH", func() {
		It("returns the new SSH asset of the project, which List then returns too", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)

			asset, err := assets.CreateSSH(ctx, alice, "payments", "bastion", map[string]string{"env": "prod"}, target, secretInput)

			Expect(err).NotTo(HaveOccurred())
			Expect(asset.ID).NotTo(BeZero())
			Expect(asset.ProjectID).To(Equal(project.ID))
			Expect(asset.Name).To(Equal("bastion"))
			Expect(asset.Kind).To(Equal(model.AssetKindSSH))
			Expect(asset.Labels).To(Equal(map[string]string{"env": "prod"}))
			Expect(asset.SSH).To(Equal(&model.SSHTarget{
				Host:     "bastion.example",
				Port:     22,
				HostKey:  hostKey,
				UserName: "deploy",
				Secret: model.StoredSSHSecret{
					EngineName: "test-engine",
					Reference:  "reference-1",
					Kind:       model.SSHSecretKindPassword,
				},
			}))
			Expect(assets.List(ctx, "payments")).To(ConsistOf(asset))
		})

		It("returns ErrPermissionDenied for a project that doesn't exist and stores nothing in the engine", func(ctx SpecContext) {
			_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

			Expect(err).To(MatchError(ErrPermissionDenied))
			Expect(engine.values).To(BeEmpty())
		})

		It("creates the asset for a user who may only create assets", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)
			bob := storetest.AddUser(ctx, units, "bob")
			storetest.AddBoundRole(ctx, units, project.ID, bob, "asset-author", model.ProjectPermissions{CreateAssets: true})

			asset, err := assets.CreateSSH(ctx, bob, "payments", "bastion", nil, target, secretInput)

			Expect(err).NotTo(HaveOccurred())
			Expect(assets.List(ctx, "payments")).To(HaveExactElements(HaveField("ID", asset.ID)))
		})

		DescribeTable("returns ErrPermissionDenied and stores nothing for a user",
			func(ctx SpecContext, heldPermissions *model.ProjectPermissions) {
				project := newPaymentsOfAlice(ctx)
				bob := storetest.AddUser(ctx, units, "bob")

				if heldPermissions != nil {
					storetest.AddBoundRole(ctx, units, project.ID, bob, "held", *heldPermissions)
				}

				_, err := assets.CreateSSH(ctx, bob, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(ErrPermissionDenied))
				Expect(engine.values).To(BeEmpty())
				Expect(assets.List(ctx, "payments")).To(BeEmpty())
			},
			Entry("without a role in the project", nil),
			Entry("who holds every permission but the one to create assets", &model.ProjectPermissions{
				CreateRoles:       true,
				Escalate:          true,
				CreateBindings:    true,
				Bind:              true,
				UpdateAssetLabels: true,
			}),
		)

		It("creates an asset with labels for a user who may create assets and change labels", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)
			bob := storetest.AddUser(ctx, units, "bob")
			storetest.AddBoundRole(ctx, units, project.ID, bob, "asset-author", model.ProjectPermissions{CreateAssets: true})
			storetest.AddBoundRole(ctx, units, project.ID, bob, "labeler", model.ProjectPermissions{UpdateAssetLabels: true})

			asset, err := assets.CreateSSH(ctx, bob, "payments", "bastion", map[string]string{"env": "prod"}, target, secretInput)

			Expect(err).NotTo(HaveOccurred())
			Expect(asset.Labels).To(Equal(map[string]string{"env": "prod"}))
		})

		It("creates an asset with an empty map of labels for a user who may only create assets", func(ctx SpecContext) {
			project := newPaymentsOfAlice(ctx)
			bob := storetest.AddUser(ctx, units, "bob")
			storetest.AddBoundRole(ctx, units, project.ID, bob, "asset-author", model.ProjectPermissions{CreateAssets: true})

			_, err := assets.CreateSSH(ctx, bob, "payments", "bastion", map[string]string{}, target, secretInput)

			Expect(err).NotTo(HaveOccurred())
		})

		DescribeTable("returns ErrPermissionDenied and stores nothing for an asset with labels, for a user",
			func(ctx SpecContext, heldPermissions model.ProjectPermissions) {
				project := newPaymentsOfAlice(ctx)
				bob := storetest.AddUser(ctx, units, "bob")
				storetest.AddBoundRole(ctx, units, project.ID, bob, "held", heldPermissions)

				_, err := assets.CreateSSH(ctx, bob, "payments", "bastion", map[string]string{"env": "prod"}, target, secretInput)

				Expect(err).To(MatchError(ErrPermissionDenied))
				Expect(engine.values).To(BeEmpty())
				Expect(assets.List(ctx, "payments")).To(BeEmpty())
			},
			Entry("who may create assets but not change labels", model.ProjectPermissions{CreateAssets: true}),
			Entry("who may change labels but not create assets", model.ProjectPermissions{UpdateAssetLabels: true}),
			Entry("who holds every permission but the one to change labels", model.ProjectPermissions{
				CreateRoles:    true,
				Escalate:       true,
				CreateBindings: true,
				Bind:           true,
				CreateAssets:   true,
			}),
		)

		DescribeTable("returns ErrPermissionDenied and stores nothing for a user without the permission who sends",
			func(ctx SpecContext, change func()) {
				newPaymentsOfAlice(ctx)
				bob := storetest.AddUser(ctx, units, "bob")

				change()

				_, err := assets.CreateSSH(ctx, bob, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(ErrPermissionDenied))
				Expect(engine.values).To(BeEmpty())
			},
			Entry("a value that isn't a private key", func() { secretInput.Kind = model.SSHSecretKindPrivateKey }),
			Entry("a host key that isn't a public key", func() { target.HostKey = "ssh-ed25519 AAAA" }),
			Entry("an empty password", func() { secretInput.Value = secret.NewBytes(nil) }),
		)

		It("returns ErrPermissionDenied to a user who may create assets only in another project", func(ctx SpecContext) {
			newPaymentsOfAlice(ctx)

			_, err := projects.Create(ctx, storetest.AddUser(ctx, units, "bob"), "billing")
			Expect(err).NotTo(HaveOccurred())

			_, err = assets.CreateSSH(ctx, alice, "billing", "bastion", nil, target, secretInput)

			Expect(err).To(MatchError(ErrPermissionDenied))
			Expect(engine.values).To(BeEmpty())
		})

		It("returns ErrPermissionDenied, not ErrAssetNameTaken, to a user without the permission", func(ctx SpecContext) {
			newPaymentsOfAlice(ctx)
			bob := storetest.AddUser(ctx, units, "bob")

			_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)
			Expect(err).NotTo(HaveOccurred())

			_, err = assets.CreateSSH(ctx, bob, "payments", "bastion", nil, target, secretInput)

			Expect(err).To(MatchError(ErrPermissionDenied))
			Expect(engine.values).To(HaveLen(1))
		})

		When("the user may create assets in the project", func() {
			BeforeEach(func(ctx SpecContext) {
				newPaymentsOfAlice(ctx)
			})

			It("stores the password in the engine", func(ctx SpecContext) {
				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).NotTo(HaveOccurred())
				Expect(engine.values).To(Equal(map[secretengine.Reference][]byte{"reference-1": []byte("the value")}))
			})

			It("returns ErrAssetNameTaken when another asset has the name, and deletes nothing from the engine", func(ctx SpecContext) {
				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)
				Expect(err).NotTo(HaveOccurred())

				_, err = assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(model.ErrAssetNameTaken))
				Expect(engine.values).To(HaveLen(2))
			})

			It("returns ErrSSHPasswordEmpty for an empty password and stores nothing", func(ctx SpecContext) {
				secretInput.Value = secret.NewBytes(nil)

				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(ErrSSHPasswordEmpty))
				Expect(engine.values).To(BeEmpty())
				Expect(assets.List(ctx, "payments")).To(BeEmpty())
			})

			It("stores a private key that has no passphrase in the engine", func(ctx SpecContext) {
				privateKey := newPrivateKey()
				secretInput.Kind = model.SSHSecretKindPrivateKey
				secretInput.Value = secret.NewBytes(privateKey)

				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).NotTo(HaveOccurred())
				Expect(engine.values).To(Equal(map[secretengine.Reference][]byte{"reference-1": privateKey}))
			})

			It("returns ErrPrivateKeyEncrypted for an encrypted private key and stores nothing", func(ctx SpecContext) {
				secretInput.Kind = model.SSHSecretKindPrivateKey
				secretInput.Value = secret.NewBytes(pem.EncodeToMemory(&pem.Block{
					Type:    "RSA PRIVATE KEY",
					Headers: map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "AES-128-CBC,00000000000000000000000000000000"},
					Bytes:   []byte("the encrypted key"),
				}))

				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(sshkey.ErrPrivateKeyEncrypted))
				Expect(engine.values).To(BeEmpty())
				Expect(assets.List(ctx, "payments")).To(BeEmpty())
			})

			It("returns ErrPrivateKeyInvalid for a value that isn't a private key and stores nothing", func(ctx SpecContext) {
				secretInput.Kind = model.SSHSecretKindPrivateKey

				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(sshkey.ErrPrivateKeyInvalid))
				Expect(engine.values).To(BeEmpty())
				Expect(assets.List(ctx, "payments")).To(BeEmpty())
			})

			It("returns ErrHostKeyInvalid for a host key that isn't a public key and stores nothing", func(ctx SpecContext) {
				target.HostKey = "ssh-ed25519 AAAA"

				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(sshkey.ErrHostKeyInvalid))
				Expect(engine.values).To(BeEmpty())
				Expect(assets.List(ctx, "payments")).To(BeEmpty())
			})

			It("stores nothing for a password or private key of an unknown kind", func(ctx SpecContext) {
				secretInput.Kind = "certificate"

				_, err := assets.CreateSSH(ctx, alice, "payments", "bastion", nil, target, secretInput)

				Expect(err).To(MatchError(ContainSubstring(`unknown SSH secret kind "certificate"`)))
				Expect(engine.values).To(BeEmpty())
				Expect(assets.List(ctx, "payments")).To(BeEmpty())
			})
		})
	})

	Describe("List", func() {
		It("returns ErrProjectNotFound for a project that doesn't exist", func(ctx SpecContext) {
			_, err := assets.List(ctx, "payments")

			Expect(err).To(MatchError(model.ErrProjectNotFound))
		})
	})
})

func newPrivateKey() []byte {
	GinkgoHelper()

	_, key, err := ed25519.GenerateKey(nil)
	Expect(err).NotTo(HaveOccurred())

	block, err := ssh.MarshalPrivateKey(key, "")
	Expect(err).NotTo(HaveOccurred())

	return pem.EncodeToMemory(block)
}

type fakeEngine struct {
	values map[secretengine.Reference][]byte
	stored int
}

func (f *fakeEngine) Store(_ context.Context, value secret.Bytes) (secretengine.Reference, error) {
	f.stored++
	reference := secretengine.Reference(fmt.Sprintf("reference-%d", f.stored))
	f.values[reference] = value.Reveal()

	return reference, nil
}

func (f *fakeEngine) Fetch(_ context.Context, reference secretengine.Reference) (secret.Bytes, error) {
	value, ok := f.values[reference]
	if !ok {
		return secret.Bytes{}, secretengine.ErrNotFound
	}

	return secret.NewBytes(value), nil
}

func (f *fakeEngine) Delete(_ context.Context, reference secretengine.Reference) error {
	_, ok := f.values[reference]
	if !ok {
		return secretengine.ErrNotFound
	}

	delete(f.values, reference)

	return nil
}
