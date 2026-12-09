package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

const insertValue = `INSERT INTO secret_engine.secrets (id, value) VALUES ($1, $2)`

const selectValue = `SELECT value FROM secret_engine.secrets WHERE id = $1`

const deleteValue = `DELETE FROM secret_engine.secrets WHERE id = $1`

const deleteStoredBefore = `
DELETE FROM secret_engine.secrets AS stored
WHERE stored.created_at < $1
    AND NOT EXISTS (SELECT 1 FROM unnest($2::uuid[]) AS kept (id) WHERE kept.id = stored.id)`

// Engine stores secret values in the table that CreateSchema creates. A
// reference is the ID of a value's row.
type Engine struct {
	pool *pgxpool.Pool
}

// New returns an Engine on pool.
func New(pool *pgxpool.Pool) *Engine {
	return &Engine{pool: pool}
}

// Store saves the value in a new row and returns the row's ID as the
// reference.
func (e *Engine) Store(ctx context.Context, value secret.Bytes) (secretengine.Reference, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return "", fmt.Errorf("creating a reference in the Postgres secret engine: %w", err)
	}

	_, err = e.pool.Exec(ctx, insertValue, pgtype.UUID{Bytes: id, Valid: true}, value.Reveal())
	if err != nil {
		return "", fmt.Errorf("storing a value in the Postgres secret engine: %w", err)
	}

	return secretengine.Reference(id.String()), nil
}

// Fetch returns the value in the row that the reference names. If there is no
// such row, it returns secretengine.ErrNotFound.
func (e *Engine) Fetch(ctx context.Context, reference secretengine.Reference) (secret.Bytes, error) {
	id, err := rowID(reference)
	if err != nil {
		return secret.Bytes{}, err
	}

	var value []byte

	err = e.pool.QueryRow(ctx, selectValue, id).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return secret.Bytes{}, secretengine.ErrNotFound
	}

	if err != nil {
		return secret.Bytes{}, fmt.Errorf("fetching a value from the Postgres secret engine: %w", err)
	}

	return secret.NewBytes(value), nil
}

// Delete removes the row that the reference names. If there is no such row,
// it returns secretengine.ErrNotFound.
func (e *Engine) Delete(ctx context.Context, reference secretengine.Reference) error {
	id, err := rowID(reference)
	if err != nil {
		return err
	}

	deleted, err := e.pool.Exec(ctx, deleteValue, id)
	if err != nil {
		return fmt.Errorf("deleting a value from the Postgres secret engine: %w", err)
	}

	if deleted.RowsAffected() == 0 {
		return secretengine.ErrNotFound
	}

	return nil
}

// DeleteStoredBefore removes every row that was stored before the time,
// except the rows that the references in keep name, and returns how many it
// removed. The database's clock says when a row was stored. A reference in
// keep that names no row is skipped.
func (e *Engine) DeleteStoredBefore(ctx context.Context, before time.Time, keep []secretengine.Reference) (int, error) {
	keptIDs := make([]pgtype.UUID, 0, len(keep))

	for _, reference := range keep {
		id, err := rowID(reference)
		if err != nil {
			continue
		}

		keptIDs = append(keptIDs, id)
	}

	deleted, err := e.pool.Exec(ctx, deleteStoredBefore, before, keptIDs)
	if err != nil {
		return 0, fmt.Errorf("deleting old values from the Postgres secret engine: %w", err)
	}

	return int(deleted.RowsAffected()), nil
}

func rowID(reference secretengine.Reference) (pgtype.UUID, error) {
	var id pgtype.UUID

	err := id.Scan(string(reference))
	if err != nil {
		return pgtype.UUID{}, secretengine.ErrNotFound
	}

	return id, nil
}
