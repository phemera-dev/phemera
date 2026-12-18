package service

import (
	"context"
	"errors"
	"time"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/secretengine"
)

// UnreferencedSecretMinAge is how long a stored secret that nothing refers to
// stays before DeleteUnreferenced deletes it. It leaves CreateSSH time to add
// the asset that refers to the secret.
const UnreferencedSecretMinAge = time.Hour

// unreferencedSecretsPerList is how many stored secrets DeleteUnreferenced
// reads at once.
const unreferencedSecretsPerList = 100

// engineDeleteTimeout bounds one call to an engine, which runs while the
// tracking row is locked.
const engineDeleteTimeout = 30 * time.Second

// FailedDeletion is a stored secret that DeleteUnreferenced couldn't delete,
// with the reason.
type FailedDeletion struct {
	Secret model.StoredSecret
	Err    error
}

// DeletionResult says what DeleteUnreferenced did with each stored secret it
// found.
type DeletionResult struct {
	// Deleted were deleted from their engine, or were already gone from it,
	// and their tracking rows were deleted.
	Deleted []model.StoredSecret
	// UnknownEngine name an engine that isn't set up. They stay.
	UnknownEngine []model.StoredSecret
	// Failed stay, and a later run tries again.
	Failed []FailedDeletion
}

// UnreferencedSecrets deletes stored secrets that nothing refers to.
type UnreferencedSecrets struct {
	secrets model.UnreferencedSecrets
	engines *secretengine.Engines
}

// NewUnreferencedSecrets returns UnreferencedSecrets that find stored secrets
// in secrets and delete their values from the engine in engines that each
// names.
func NewUnreferencedSecrets(secrets model.UnreferencedSecrets, engines *secretengine.Engines) *UnreferencedSecrets {
	return &UnreferencedSecrets{secrets: secrets, engines: engines}
}

// DeleteUnreferenced deletes every stored secret that nothing refers to and
// that was written longer than UnreferencedSecretMinAge ago: first its value
// from the engine, then its tracking row. A failed deletion doesn't stop it.
// It returns an error only if it can't list the stored secrets.
func (u *UnreferencedSecrets) DeleteUnreferenced(ctx context.Context) (DeletionResult, error) {
	var (
		result DeletionResult
		after  *model.StoredSecret
	)

	for {
		found, err := u.secrets.ListUnreferenced(ctx, UnreferencedSecretMinAge, after, unreferencedSecretsPerList)
		if err != nil {
			return result, err
		}

		for _, stored := range found {
			u.deleteOne(ctx, stored, &result)
		}

		if len(found) < unreferencedSecretsPerList {
			return result, nil
		}

		after = &found[len(found)-1]
	}
}

func (u *UnreferencedSecrets) deleteOne(ctx context.Context, stored model.StoredSecret, result *DeletionResult) {
	engine, err := u.engines.ByName(stored.EngineName)
	if err != nil {
		result.UnknownEngine = append(result.UnknownEngine, stored)

		return
	}

	deleted, err := u.secrets.DeleteUnreferenced(ctx, stored, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, engineDeleteTimeout)
		defer cancel()

		err := engine.Delete(ctx, secretengine.Reference(stored.Reference))
		if errors.Is(err, secretengine.ErrNotFound) {
			return nil
		}

		return err
	})

	switch {
	case err != nil:
		result.Failed = append(result.Failed, FailedDeletion{Secret: stored, Err: err})
	case deleted:
		result.Deleted = append(result.Deleted, stored)
	}
}
