package secretengine_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/secretengine"
)

func TestNewReferenceReturnsARandomUUID(t *testing.T) {
	t.Parallel()

	// act
	first, firstErr := secretengine.NewReference()
	second, secondErr := secretengine.NewReference()

	// assert
	require.NoError(t, firstErr)
	require.NoError(t, secondErr)
	assert.NotEqual(t, first, second)

	id, err := uuid.Parse(string(first))
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(4), id.Version())
	assert.Equal(t, id.String(), string(first))
}
