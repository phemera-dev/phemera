// Package ticket reads admission tickets. The authority issues one for each
// session, and the ssh-proxy checks it before it calls the authority.
package ticket

import (
	"errors"
	"strings"

	"github.com/phemera-dev/phemera/internal/secret"
)

// Claims are the parts of an admission ticket that the ssh-proxy acts on.
type Claims struct {
	// ClientKeyFingerprint is the SHA256 fingerprint of the SSH public key
	// that the client has to hold, like "SHA256:nThbg6kXUpJW...".
	ClientKeyFingerprint string
	// AuthorityTicket is what the ssh-proxy redeems at the authority.
	AuthorityTicket secret.String
}

// Verifier checks an admission ticket without calling the authority.
type Verifier interface {
	// Verify returns the claims of the ticket, or an error for a ticket that
	// can't be used. The ssh-proxy logs the error, so it must not hold the
	// ticket.
	Verify(ticket secret.String) (Claims, error)
}

// errNotUnsigned means a ticket isn't an ID, a dot and a fingerprint.
var errNotUnsigned = errors.New("the ticket isn't a ticket ID, a dot and the fingerprint of the client's key")

// Unsigned takes a ticket that is the ID of the authority's ticket, a dot and
// the fingerprint of the client's key, like
// "4f1c2a7e-9d3b-4c8a-b5e6-1a2b3c4d5e6f.SHA256:nThbg6kXUpJW...". Nobody
// signed it, so the ticket doesn't bind the key: whoever holds a ticket ID
// can name their own key. The authority still checks the ID.
type Unsigned struct{}

// Verify splits the ticket at its first dot into the ticket ID for the
// authority and the fingerprint of the client's key.
func (Unsigned) Verify(ticket secret.String) (Claims, error) {
	id, fingerprint, found := strings.Cut(ticket.Reveal(), ".")
	if !found || id == "" || !strings.HasPrefix(fingerprint, "SHA256:") || len(fingerprint) == len("SHA256:") {
		return Claims{}, errNotUnsigned
	}

	return Claims{ClientKeyFingerprint: fingerprint, AuthorityTicket: secret.New(id)}, nil
}
