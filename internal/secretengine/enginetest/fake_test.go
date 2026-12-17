package enginetest_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
	"github.com/phemera-dev/phemera/internal/secretengine/enginetest"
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
