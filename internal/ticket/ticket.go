// Package ticket handles admission tickets
package ticket

import (
	"github.com/google/uuid"

	"github.com/phemera-dev/phemera/internal/secret"
)

// Claims contains the ticket claims
type Claims struct {
	// ClientKeyFingerprint is the SHA256 fingerprint of the SSH public key
	// that the client has to hold, like "SHA256:nThbg6kXUpJW...".
	ClientKeyFingerprint string
	stubKeyCheck         bool
}

// AllowsKey reports whether the ticket permits the presented SSH key.
// A missing fingerprint alone must never authorize a key.
func (c Claims) AllowsKey(fingerprint string) bool {
	if c.ClientKeyFingerprint != "" {
		return c.ClientKeyFingerprint == fingerprint
	}

	// TODO(#285): Bind the CLI's ephemeral key to the admission ticket.
	// Until then, UUID tickets accept any key proven in the SSH handshake.
	return c.stubKeyCheck
}

// Opaque checks the format of authority-issued bearer tickets. Only
// PrepareSession can authorize the session and consume the ticket.
type Opaque struct{}

// Verify accepts the same canonical UUID spelling as CheckTicket.
func (Opaque) Verify(admissionTicket secret.String) (Claims, error) {
	if !ValidID(admissionTicket) {
		return Claims{}, ErrInvalid
	}

	return Claims{stubKeyCheck: true}, nil
}

// ValidID checks syntax only. The authority decides whether the ID is usable.
func ValidID(admissionTicket secret.String) bool {
	value := admissionTicket.Reveal()
	id, err := uuid.Parse(value)

	return err == nil && id.String() == value
}

// Verifier checks an admission ticket without calling the authority.
type Verifier interface {
	// Verify returns the claims of the ticket, or an error for a ticket that
	// can't be used. The ssh-proxy logs the error, so it must not hold the
	// ticket.
	Verify(ticket secret.String) (Claims, error)
}

// Unsigned takes a ticket that consists of the fingerprint of the client's
// key and nothing else. Nobody signed such a ticket, so everyone can write
// one for their own key.
type Unsigned struct{}

// Verify returns the ticket's text as the fingerprint of the client's key.
func (Unsigned) Verify(ticket secret.String) (Claims, error) {
	return Claims{ClientKeyFingerprint: ticket.Reveal()}, nil
}
