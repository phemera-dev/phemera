package model

import (
	"context"
	"errors"
	"time"
)

// ErrStoredSecretGone means the tracking row of a stored secret was deleted,
// or something already refers to it. The value it tracked may be gone from
// its engine.
var ErrStoredSecretGone = errors.New("the stored secret is gone")

// StoredSecret tracks one value in a secret engine, so that a value nothing
// refers to can be found and deleted. It doesn't hold the value.
type StoredSecret struct {
	// EngineName names the secret engine.
	EngineName string
	// Reference names the value within that engine.
	Reference string
	// WrittenAt is when the database added the tracking row.
	WrittenAt time.Time
}

// NewStoredSecret returns the stored secret with the reference in the engine
// named engineName, for StoredSecretWriter. It leaves WrittenAt unset,
// because the database sets it when it adds the tracking row.
func NewStoredSecret(engineName, reference string) *StoredSecret {
	return &StoredSecret{EngineName: engineName, Reference: reference}
}

// StoredSecretWriter belongs to a Unit. It records writes, which the unit
// runs at Commit.
type StoredSecretWriter interface {
	// Add records the insert of a tracking row that nothing refers to.
	Add(stored *StoredSecret)
	// MarkReferenced records that something refers to the stored secret.
	// Commit returns ErrStoredSecretGone if no tracking row that nothing
	// refers to has its engine name and reference.
	MarkReferenced(stored *StoredSecret)
}

// UnreferencedSecrets finds and deletes stored secrets that nothing refers
// to.
type UnreferencedSecrets interface {
	// ListUnreferenced returns at most limit stored secrets that nothing
	// refers to and that were written longer than minAge ago, by the
	// database's clock. They are ordered by WrittenAt, then engine name and
	// reference. With after, it returns only those that come after it in
	// that order.
	ListUnreferenced(ctx context.Context, minAge time.Duration, after *StoredSecret, limit int) ([]StoredSecret, error)
	// DeleteUnreferenced locks the tracking row of the stored secret, calls
	// deleteValue and then deletes the row, in one transaction. If
	// deleteValue fails, the row stays and the error is returned. It returns
	// false and calls nothing if the row is gone, something refers to it, or
	// another transaction holds its lock. While the lock is held,
	// StoredSecretWriter.MarkReferenced waits for it.
	DeleteUnreferenced(ctx context.Context, stored StoredSecret, deleteValue func(context.Context) error) (bool, error)
}
