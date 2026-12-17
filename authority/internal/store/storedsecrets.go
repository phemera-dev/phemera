package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phemera-dev/phemera/authority/internal/db/sqlc"
	"github.com/phemera-dev/phemera/authority/internal/model"
)

// StoredSecretWriter belongs to a unit of work. It records writes, which the
// unit runs at Commit.
type StoredSecretWriter struct {
	unit *Unit
}

// Add records the insert of a tracking row that nothing refers to. The
// database sets the time it was written.
func (s *StoredSecretWriter) Add(stored *model.StoredSecret) {
	s.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		err := queries.InsertStoredSecret(ctx, sqlc.InsertStoredSecretParams{
			EngineName: stored.EngineName,
			Reference:  stored.Reference,
		})
		if err != nil {
			return fmt.Errorf("tracking the stored secret: %w", err)
		}

		return nil
	})
}

// MarkReferenced records that something refers to the stored secret. Commit
// returns model.ErrStoredSecretGone if no tracking row that nothing refers to
// has its engine name and reference.
func (s *StoredSecretWriter) MarkReferenced(stored *model.StoredSecret) {
	s.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		marked, err := queries.MarkStoredSecretReferenced(ctx, sqlc.MarkStoredSecretReferencedParams{
			EngineName: stored.EngineName,
			Reference:  stored.Reference,
		})
		if err != nil {
			return fmt.Errorf("marking the stored secret as referenced: %w", err)
		}

		if marked == 0 {
			return model.ErrStoredSecretGone
		}

		return nil
	})
}

// UnreferencedSecrets finds and deletes the tracking rows of stored secrets
// that nothing refers to.
type UnreferencedSecrets struct {
	pool *pgxpool.Pool
}

// ListUnreferenced returns at most limit stored secrets that nothing refers
// to and that were written longer than minAge ago, by the database's clock,
// ordered by the time they were written, then engine name and reference.
// With after, it returns only those that come after it in that order.
func (u *UnreferencedSecrets) ListUnreferenced(
	ctx context.Context,
	minAge time.Duration,
	after *model.StoredSecret,
	limit int,
) ([]model.StoredSecret, error) {
	params := sqlc.ListUnreferencedStoredSecretsParams{
		MinAge:         pgtype.Interval{Microseconds: minAge.Microseconds(), Valid: true},
		AfterWrittenAt: pgtype.Timestamptz{InfinityModifier: pgtype.NegativeInfinity, Valid: true},
		MaxRows:        int64(limit),
	}

	if after != nil {
		params.AfterWrittenAt = databaseTime(after.WrittenAt)
		params.AfterEngineName = after.EngineName
		params.AfterReference = after.Reference
	}

	rows, err := sqlc.New(u.pool).ListUnreferencedStoredSecrets(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("listing the stored secrets that nothing refers to: %w", err)
	}

	stored := make([]model.StoredSecret, 0, len(rows))

	for _, row := range rows {
		stored = append(stored, model.StoredSecret{
			EngineName: row.EngineName,
			Reference:  row.Reference,
			WrittenAt:  row.WrittenAt.Time,
		})
	}

	return stored, nil
}

// DeleteUnreferenced locks the tracking row of the stored secret, calls
// deleteValue and then deletes the row, in one transaction. If deleteValue
// fails, the row stays and the error is returned. It returns false and calls
// nothing if the row is gone, something refers to it, or another transaction
// holds its lock.
func (u *UnreferencedSecrets) DeleteUnreferenced(
	ctx context.Context,
	stored model.StoredSecret,
	deleteValue func(context.Context) error,
) (bool, error) {
	deleted := false

	err := pgx.BeginFunc(ctx, u.pool, func(tx pgx.Tx) error {
		queries := sqlc.New(tx)

		_, err := queries.LockUnreferencedStoredSecret(ctx, sqlc.LockUnreferencedStoredSecretParams{
			EngineName: stored.EngineName,
			Reference:  stored.Reference,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("locking the stored secret: %w", err)
		}

		err = deleteValue(ctx)
		if err != nil {
			return err
		}

		err = queries.DeleteStoredSecret(ctx, sqlc.DeleteStoredSecretParams{
			EngineName: stored.EngineName,
			Reference:  stored.Reference,
		})
		if err != nil {
			return fmt.Errorf("deleting the tracking row of the stored secret: %w", err)
		}

		deleted = true

		return nil
	})
	if err != nil {
		return false, err
	}

	return deleted, nil
}
