package enginetest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/authority/internal/secretengine/enginetest"
	"github.com/phemera-dev/phemera/internal/secret"
)

func TestFakeEngineStoresAndDeletesSecrets(t *testing.T) {
	t.Parallel()

	// arrange
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{}}
	value := secret.NewBytes([]byte("test value"))

	// act
	require.NoError(t, engine.Store(t.Context(), "reference", value))
	stored, err := engine.Fetch(t.Context(), "reference")
	require.NoError(t, err)
	require.NoError(t, engine.Delete(t.Context(), "reference"))
	_, fetchErr := engine.Fetch(t.Context(), "reference")
	deleteErr := engine.Delete(t.Context(), "reference")

	// assert
	assert.Equal(t, value.Reveal(), stored.Reveal())
	require.ErrorIs(t, fetchErr, secretengine.ErrNotFound)
	require.ErrorIs(t, deleteErr, secretengine.ErrNotFound)
	assert.Empty(t, engine.Values)
	assert.Equal(t, 2, engine.Fetches)
}

func TestFakeEngineKeepsTheValueOfATakenReference(t *testing.T) {
	t.Parallel()

	// arrange
	engine := &enginetest.FakeEngine{Values: map[secretengine.Reference][]byte{"reference": []byte("first")}}

	// act
	err := engine.Store(t.Context(), "reference", secret.NewBytes([]byte("second")))

	// assert
	require.ErrorIs(t, err, secretengine.ErrReferenceTaken)
	assert.Equal(t, []byte("first"), engine.Values["reference"])
}

func TestFakeEngineReturnsTheErrorsItWasGiven(t *testing.T) {
	t.Parallel()

	// arrange
	storeErr := errors.New("store failed")
	deleteErr := errors.New("delete failed")
	engine := &enginetest.FakeEngine{
		Values:    map[secretengine.Reference][]byte{"reference": []byte("value")},
		StoreErr:  storeErr,
		DeleteErr: deleteErr,
	}

	// act
	gotStoreErr := engine.Store(t.Context(), "other", secret.NewBytes([]byte("value")))
	gotDeleteErr := engine.Delete(t.Context(), "reference")

	// assert
	require.ErrorIs(t, gotStoreErr, storeErr)
	require.ErrorIs(t, gotDeleteErr, deleteErr)
	assert.Equal(t, map[secretengine.Reference][]byte{"reference": []byte("value")}, engine.Values)
}

func TestFakeEngineCallsItsFunctionsAroundStore(t *testing.T) {
	t.Parallel()

	// arrange
	var calls []string

	engine := &enginetest.FakeEngine{
		Values:   map[secretengine.Reference][]byte{},
		StoreErr: errors.New("store failed"),
		BeforeStore: func(_ context.Context, reference secretengine.Reference) {
			calls = append(calls, "before "+string(reference))
		},
		AfterStore: func(_ context.Context, reference secretengine.Reference) {
			calls = append(calls, "after "+string(reference))
		},
	}

	// act
	err := engine.Store(t.Context(), "reference", secret.NewBytes([]byte("value")))

	// assert
	require.Error(t, err)
	assert.Equal(t, []string{"before reference", "after reference"}, calls)
}
