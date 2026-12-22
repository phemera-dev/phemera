package ticket_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/ticket"
)

func TestUnsignedReturnsTheTicketAsTheFingerprintOfTheClientKey(t *testing.T) {
	t.Parallel()

	// arrange
	fingerprint := "SHA256:nThbg6kXUpJWGl7E1IGOCspRomTxdCARLviKw6E5SY8"

	// act
	claims, err := ticket.Unsigned{}.Verify(secret.New(fingerprint))

	// assert
	require.NoError(t, err)
	assert.Equal(t, ticket.Claims{ClientKeyFingerprint: fingerprint}, claims)
}

func TestOnlyUUIDTicketsStubTheClientKeyCheck(t *testing.T) {
	t.Parallel()

	var empty ticket.Claims

	assert.False(t, empty.AllowsKey("SHA256:other"))

	claims, err := ticket.Opaque{}.Verify(secret.New("9a735bfb-9035-4e07-977d-5f5a6939595b"))
	require.NoError(t, err)
	assert.True(t, claims.AllowsKey("SHA256:other"))

	claims.ClientKeyFingerprint = "SHA256:expected"
	assert.True(t, claims.AllowsKey("SHA256:expected"))
	assert.False(t, claims.AllowsKey("SHA256:other"))
}
