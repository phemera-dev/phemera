package service

import (
	"context"
	"fmt"

	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

type fakeEngine struct {
	values  map[secretengine.Reference][]byte
	stored  int
	fetches int
}

func (f *fakeEngine) Store(_ context.Context, value secret.Bytes) (secretengine.Reference, error) {
	f.stored++
	reference := secretengine.Reference(fmt.Sprintf("reference-%d", f.stored))
	f.values[reference] = value.Reveal()

	return reference, nil
}

func (f *fakeEngine) Fetch(_ context.Context, reference secretengine.Reference) (secret.Bytes, error) {
	f.fetches++

	value, ok := f.values[reference]
	if !ok {
		return secret.Bytes{}, secretengine.ErrNotFound
	}

	return secret.NewBytes(value), nil
}

func (f *fakeEngine) Delete(_ context.Context, reference secretengine.Reference) error {
	_, ok := f.values[reference]
	if !ok {
		return secretengine.ErrNotFound
	}

	delete(f.values, reference)

	return nil
}
