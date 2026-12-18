package enginetest_test

import (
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
	reference, err := engine.Store(t.Context(), value)
	require.NoError(t, err)
	stored, err := engine.Fetch(t.Context(), reference)
	require.NoError(t, err)
	require.NoError(t, engine.Delete(t.Context(), reference))
	_, fetchErr := engine.Fetch(t.Context(), reference)
	deleteErr := engine.Delete(t.Context(), reference)

	// assert
	assert.Equal(t, value.Reveal(), stored.Reveal())
	assert.ErrorIs(t, fetchErr, secretengine.ErrNotFound)
	assert.ErrorIs(t, deleteErr, secretengine.ErrNotFound)
	assert.Empty(t, engine.Values)
	assert.Equal(t, 2, engine.Fetches)
}
