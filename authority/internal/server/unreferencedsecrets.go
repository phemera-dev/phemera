package server

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phemera-dev/phemera/authority/internal/db"
	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/authority/internal/secretengine/postgres"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/authority/internal/store"
)

// newEngines returns the secret engines that are set up. The server and
// DeleteUnreferencedSecrets use the same ones.
func newEngines(pool *pgxpool.Pool) *secretengine.Engines {
	return secretengine.NewEngines(map[string]secretengine.Engine{builtInEngineName: postgres.New(pool)})
}

// DeleteUnreferencedSecrets deletes the passwords and private keys that no
// asset refers to and that were stored more than an hour ago, from the
// database at databaseURL and their secret engines. It fails without waiting
// if the database isn't available, and if its schema is too old. It logs
// every value it deletes or can't delete, and fails if it couldn't delete
// one.
func DeleteUnreferencedSecrets(ctx context.Context, databaseURL string) error {
	pool, err := db.OpenMigrated(ctx, databaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	secrets := service.NewUnreferencedSecrets(store.New(pool).UnreferencedSecrets(), newEngines(pool))

	result, err := secrets.DeleteUnreferenced(ctx)
	logDeletionResult(result)

	if err != nil {
		return err
	}

	if len(result.Failed) > 0 {
		return fmt.Errorf("couldn't delete %d stored secrets that nothing refers to", len(result.Failed))
	}

	return nil
}

func logDeletionResult(result service.DeletionResult) {
	for _, stored := range result.Deleted {
		slog.Info("deleted a stored secret that nothing refers to",
			"engine", stored.EngineName, "reference", stored.Reference, "written_at", stored.WrittenAt)
	}

	for _, stored := range result.UnknownEngine {
		slog.Warn("skipped a stored secret that nothing refers to, because its engine isn't set up",
			"engine", stored.EngineName, "reference", stored.Reference, "written_at", stored.WrittenAt)
	}

	for _, failed := range result.Failed {
		slog.Error("couldn't delete a stored secret that nothing refers to",
			"engine", failed.Secret.EngineName, "reference", failed.Secret.Reference, "error", failed.Err)
	}

	slog.Info("finished deleting stored secrets that nothing refers to",
		"deleted", len(result.Deleted), "unknown_engine", len(result.UnknownEngine), "failed", len(result.Failed))
}
