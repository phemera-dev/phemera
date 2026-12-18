// Package enginetest provides test helpers for secret engines.
package enginetest

import (
	"context"
	"fmt"

	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/internal/secret"
)

// FakeEngine is an in-memory engine for tests.
type FakeEngine struct {
	// Values holds the stored secrets by reference.
	Values map[secretengine.Reference][]byte
	stored int
	// Fetches counts retrieval attempts.
	Fetches int
}

// Store saves a secret and returns its reference.
func (f *FakeEngine) Store(_ context.Context, value secret.Bytes) (secretengine.Reference, error) {
	f.stored++
	reference := secretengine.Reference(fmt.Sprintf("reference-%d", f.stored))
	f.Values[reference] = value.Reveal()

	return reference, nil
}

// Fetch returns the stored secret.
func (f *FakeEngine) Fetch(_ context.Context, reference secretengine.Reference) (secret.Bytes, error) {
	f.Fetches++

	value, ok := f.Values[reference]
	if !ok {
		return secret.Bytes{}, secretengine.ErrNotFound
	}

	return secret.NewBytes(value), nil
}

// Delete removes the stored secret.
func (f *FakeEngine) Delete(_ context.Context, reference secretengine.Reference) error {
	_, ok := f.Values[reference]
	if !ok {
		return secretengine.ErrNotFound
	}

	delete(f.Values, reference)

	return nil
}
