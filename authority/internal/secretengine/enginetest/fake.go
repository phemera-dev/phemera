// Package enginetest provides test helpers for secret engines.
package enginetest

import (
	"context"

	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/internal/secret"
)

// FakeEngine is an in-memory engine for tests.
type FakeEngine struct {
	// Values holds the stored secrets by reference.
	Values map[secretengine.Reference][]byte
	// Fetches counts retrieval attempts.
	Fetches int
	// StoreErr, if set, is what Store returns, without storing anything.
	StoreErr error
	// DeleteErr, if set, is what Delete returns, without deleting anything.
	DeleteErr error
	// BeforeStore, if set, is called at the start of each Store, with the
	// reference it was given.
	BeforeStore func(ctx context.Context, reference secretengine.Reference)
	// AfterStore, if set, is called at the end of each Store, with the
	// reference it was given, whether Store succeeded or not.
	AfterStore func(ctx context.Context, reference secretengine.Reference)
}

// Store saves a secret under the reference. It returns
// secretengine.ErrReferenceTaken if it holds a value under the reference.
func (f *FakeEngine) Store(ctx context.Context, reference secretengine.Reference, value secret.Bytes) error {
	if f.BeforeStore != nil {
		f.BeforeStore(ctx, reference)
	}

	if f.AfterStore != nil {
		defer f.AfterStore(ctx, reference)
	}

	if f.StoreErr != nil {
		return f.StoreErr
	}

	_, taken := f.Values[reference]
	if taken {
		return secretengine.ErrReferenceTaken
	}

	f.Values[reference] = value.Reveal()

	return nil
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
	if f.DeleteErr != nil {
		return f.DeleteErr
	}

	_, ok := f.Values[reference]
	if !ok {
		return secretengine.ErrNotFound
	}

	delete(f.Values, reference)

	return nil
}
