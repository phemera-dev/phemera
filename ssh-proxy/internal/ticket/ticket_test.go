package ticket_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/ticket"
)

const (
	ticketID    = "4f1c2a7e-9d3b-4c8a-b5e6-1a2b3c4d5e6f"
	fingerprint = "SHA256:nThbg6kXUpJWGl7E1IGOCspRomTxdCARLviKw6E5SY8"
)

func TestUnsignedSplitsTheTicketIntoTheTicketIDAndTheFingerprint(t *testing.T) {
	t.Parallel()

	// act
	claims, err := ticket.Unsigned{}.Verify(secret.New(ticketID + "." + fingerprint))

	// assert
	require.NoError(t, err)
	assert.Equal(t, fingerprint, claims.ClientKeyFingerprint)
	assert.Equal(t, ticketID, claims.AuthorityTicket.Reveal())
}

func TestUnsignedRefusesATicketOfAnotherForm(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"only a fingerprint":         fingerprint,
		"only a ticket ID":           ticketID,
		"no ticket ID":               "." + fingerprint,
		"no fingerprint":             ticketID + ".",
		"fingerprint without a hash": ticketID + ".SHA256:",
		"MD5 fingerprint":            ticketID + ".MD5:16:27:ac:a5:76:28:2d:36:63:1b:56:4d:eb:df:a6:48",
	}

	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := ticket.Unsigned{}.Verify(secret.New(text))

			// assert
			require.EqualError(t, err, "the ticket isn't a ticket ID, a dot and the fingerprint of the client's key")
		})
	}
}
