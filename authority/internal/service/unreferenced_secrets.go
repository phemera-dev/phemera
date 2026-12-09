package service

import (
	"context"
	"fmt"
	"time"

	"github.com/phemera-dev/phemera/internal/secretengine"
)

const unreferencedSecretMinAge = time.Hour

// SecretReferenceLister lists the references that assets hold in secret
// engines.
type SecretReferenceLister interface {
	// ListSecretReferences returns the references that the assets of every
	// project hold, by the name of their secret engine, and the database's
	// time when it read them.
	ListSecretReferences(ctx context.Context) (referencesByEngineName map[string][]string, listedAt time.Time, err error)
}

// UnreferencedSecrets removes the stored passwords and private keys that no
// asset refers to, like the value that a failed CreateSSH leaves behind.
type UnreferencedSecrets struct {
	assets     SecretReferenceLister
	engines    *secretengine.Engines
	engineName string
}

// NewUnreferencedSecrets returns UnreferencedSecrets that compare the values
// in the engine that engines has under engineName with the references that
// assets lists for that engine.
func NewUnreferencedSecrets(
	assets SecretReferenceLister,
	engines *secretengine.Engines,
	engineName string,
) *UnreferencedSecrets {
	return &UnreferencedSecrets{assets: assets, engines: engines, engineName: engineName}
}

// Remove removes the values that the engine stored more than one hour before
// Remove listed the references of the assets, and that no asset refers to. It
// returns how many it removed. It removes nothing if it can't list the
// references, or if an asset holds its secret in an engine that isn't set up.
func (u *UnreferencedSecrets) Remove(ctx context.Context) (int, error) {
	engine, err := u.engines.ByName(u.engineName)
	if err != nil {
		return 0, err
	}

	referencesByEngineName, listedAt, err := u.assets.ListSecretReferences(ctx)
	if err != nil {
		return 0, err
	}

	for engineName := range referencesByEngineName {
		_, err := u.engines.ByName(engineName)
		if err != nil {
			return 0, fmt.Errorf("an asset holds its secret in an engine that isn't set up: %w", err)
		}
	}

	references := make([]secretengine.Reference, 0, len(referencesByEngineName[u.engineName]))

	for _, reference := range referencesByEngineName[u.engineName] {
		references = append(references, secretengine.Reference(reference))
	}

	return engine.DeleteStoredBefore(ctx, listedAt.Add(-unreferencedSecretMinAge), references)
}
