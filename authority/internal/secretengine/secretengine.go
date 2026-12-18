// Package secretengine has the interface of a store for secret values, like
// the password or the private key for an SSH host.
package secretengine

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/phemera-dev/phemera/internal/secret"
)

// ErrNotFound means that an engine holds no value under a reference.
var ErrNotFound = errors.New("secret not found")

// ErrReferenceTaken means that an engine already holds a value under a
// reference.
var ErrReferenceTaken = errors.New("secret reference taken")

// Reference names one stored value within an engine.
type Reference string

// NewReference returns a random reference, a UUID in its usual text form.
// Every engine accepts it. An engine that needs another form, like a path,
// derives that form from it.
func NewReference() (Reference, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return "", fmt.Errorf("creating a secret reference: %w", err)
	}

	return Reference(id.String()), nil
}

// Engine stores secret values under references that its caller chooses, and
// returns them by reference. It doesn't look into a value.
type Engine interface {
	// Store saves the value under the reference, which NewReference
	// returned. If the engine already holds a value under the reference, the
	// error wraps ErrReferenceTaken and the stored value stays as it is.
	Store(ctx context.Context, reference Reference, value secret.Bytes) error

	// Fetch returns the value that was stored under the reference. If there
	// is none, the error wraps ErrNotFound.
	Fetch(ctx context.Context, reference Reference) (secret.Bytes, error)

	// Delete removes the value that was stored under the reference. If there
	// is none, the error wraps ErrNotFound.
	Delete(ctx context.Context, reference Reference) error
}
