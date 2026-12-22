package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/authority/internal/sshkey"
	"github.com/phemera-dev/phemera/internal/secret"
)

// ErrSSHPasswordEmpty means the password for an SSH target has no characters.
var ErrSSHPasswordEmpty = errors.New("the SSH password is empty")

// AssetLister lists the assets of a project.
type AssetLister interface {
	// ListForProjectID returns the assets of the project, ordered by name.
	ListForProjectID(ctx context.Context, projectID model.ProjectID) ([]*model.Asset, error)
}

// SSHSecretInput is the password or private key that the user of a new SSH
// asset logs in with.
type SSHSecretInput struct {
	Kind model.SSHSecretKind
	// Value is the password or the private key, as Kind says.
	Value secret.Bytes
}

// SSHTargetInput is what a caller provides for the SSH host of a new asset.
type SSHTargetInput struct {
	// HostAddress is the host's DNS name or IP address.
	HostAddress string
	Port        uint16
	// HostKey is the host's public key as the key type and the key in
	// base64, like "ssh-ed25519 AAAAC3...".
	HostKey string
	// UserName is the user that phemera logs in as on the host.
	UserName string
	// Secret is the password or private key that the user logs in with.
	Secret SSHSecretInput
}

// Assets creates and lists assets.
type Assets struct {
	authorizer *Authorizer
	projects   ProjectFinder
	assets     AssetLister
	units      model.UnitFactory
	engines    *secretengine.Engines
	engineName string
}

// NewAssets returns Assets that store the password or private key for a new
// SSH asset in the engine that engines has under engineName.
func NewAssets(
	authorizer *Authorizer,
	projects ProjectFinder,
	assets AssetLister,
	units model.UnitFactory,
	engines *secretengine.Engines,
	engineName string,
) *Assets {
	return &Assets{
		authorizer: authorizer,
		projects:   projects,
		assets:     assets,
		units:      units,
		engines:    engines,
		engineName: engineName,
	}
}

// CreateSSH creates an asset for an SSH host in the project named
// projectName and returns it. It tracks the password or private key under a
// new reference, then stores it in the secret engine, then adds the asset and
// marks the reference as referred to. If a step fails, the value is left
// for DeleteUnreferenced, which deletes it once it is an hour old.
//
// It returns ErrPermissionDenied if the signed-in user may not create the
// asset in that project, ErrSSHPasswordEmpty, sshkey.ErrPrivateKeyInvalid or
// sshkey.ErrPrivateKeyEncrypted for a password or private key that phemera
// can't use, sshkey.ErrHostKeyInvalid for a host key that isn't a public key,
// model.ErrAssetNameTaken if another asset of the project has the name, and
// model.ErrStoredSecretGone if DeleteUnreferenced deleted the value before
// the asset was added.
// The API checks the form of every other value before it calls CreateSSH.
func (a *Assets) CreateSSH(
	ctx context.Context,
	signedInUserID model.UserID,
	projectName string,
	assetName string,
	labels map[string]string,
	target SSHTargetInput,
) (*model.Asset, error) {
	permissions := []permission{canCreateAssets}
	if len(labels) > 0 {
		permissions = append(permissions, canUpdateAssetLabels)
	}

	project, err := a.authorizer.authorizeInProject(ctx, signedInUserID, projectName, permissions...)
	if err != nil {
		return nil, err
	}

	err = checkSSHSecretInput(target.Secret)
	if err != nil {
		return nil, err
	}

	err = sshkey.CheckHostKey(target.HostKey)
	if err != nil {
		return nil, err
	}

	assetID, err := model.NewAssetID()
	if err != nil {
		return nil, err
	}

	engine, err := a.engines.ByName(a.engineName)
	if err != nil {
		return nil, err
	}

	reference, err := a.storeTracked(ctx, engine, target.Secret.Value)
	if err != nil {
		return nil, err
	}

	asset := &model.Asset{
		ID:        assetID,
		ProjectID: project.ID,
		Name:      assetName,
		Kind:      model.AssetKindSSH,
		Labels:    labels,
		SSH: &model.SSHTarget{
			Host:     target.HostAddress,
			Port:     target.Port,
			HostKey:  target.HostKey,
			UserName: target.UserName,
			Secret: model.StoredSSHSecret{
				EngineName: a.engineName,
				Reference:  string(reference),
				Kind:       target.Secret.Kind,
			},
		},
	}

	unit := a.units.NewUnit()
	unit.Assets().Add(asset)
	unit.StoredSecrets().MarkReferenced(model.NewStoredSecret(a.engineName, string(reference)))

	err = unit.Commit(ctx)
	if err != nil {
		return nil, err
	}

	return asset, nil
}

// storeTracked commits a tracking row for a new reference, then stores the
// value in the engine under it. The engine may be a service of its own, so
// the call to it runs outside any transaction. Whatever fails after the row
// is committed, DeleteUnreferenced finds the value by its row and deletes
// it.
func (a *Assets) storeTracked(ctx context.Context, engine secretengine.Engine, value secret.Bytes) (secretengine.Reference, error) {
	reference, err := secretengine.NewReference()
	if err != nil {
		return "", err
	}

	unit := a.units.NewUnit()
	unit.StoredSecrets().Add(model.NewStoredSecret(a.engineName, string(reference)))

	err = unit.Commit(ctx)
	if err != nil {
		return "", err
	}

	err = engine.Store(ctx, reference, value)
	if err != nil {
		return "", err
	}

	return reference, nil
}

func checkSSHSecretInput(secretInput SSHSecretInput) error {
	switch secretInput.Kind {
	case model.SSHSecretKindPassword:
		if len(secretInput.Value.Reveal()) == 0 {
			return ErrSSHPasswordEmpty
		}

		return nil
	case model.SSHSecretKindPrivateKey:
		return sshkey.CheckPrivateKey(secretInput.Value)
	default:
		return fmt.Errorf("unknown SSH secret kind %q", secretInput.Kind)
	}
}

// List returns the assets of the project named projectName, ordered by name.
// It returns model.ErrProjectNotFound if no project has that name.
func (a *Assets) List(ctx context.Context, projectName string) ([]*model.Asset, error) {
	project, err := a.projects.FindByName(ctx, projectName)
	if err != nil {
		return nil, err
	}

	return a.assets.ListForProjectID(ctx, project.ID)
}
