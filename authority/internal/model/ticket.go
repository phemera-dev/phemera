package model

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrTicketNotRedeemable means no ticket with the given ID can be
	// redeemed: there is none, it expired or it was redeemed before.
	ErrTicketNotRedeemable = errors.New("the ticket is unknown, expired or already redeemed")
	// ErrAccessSessionNotFound means no access session with the given ID
	// waits for its credential: there is none, its ticket expired or the
	// credential was issued before, or its prepared endpoint revision is
	// stale or missing.
	ErrAccessSessionNotFound = errors.New("no session with this ID waits for its credential")
)

// TicketID identifies a ticket.
type TicketID uuid.UUID

// NewTicketID returns the ID for a new ticket.
func NewTicketID() (TicketID, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return TicketID{}, fmt.Errorf("creating a ticket ID: %w", err)
	}

	return TicketID(id), nil
}

// String returns the ID in the form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.
func (id TicketID) String() string {
	return uuid.UUID(id).String()
}

// AccessSessionID identifies an asset access session, independently of its
// routing gateway or assigned worker. It is distinct from a login SessionID.
type AccessSessionID uuid.UUID

// NewAccessSessionID returns the ID for a new access session.
func NewAccessSessionID() (AccessSessionID, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return AccessSessionID{}, fmt.Errorf("creating an access session ID: %w", err)
	}

	return AccessSessionID(id), nil
}

// String returns the ID in the form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.
func (id AccessSessionID) String() string {
	return uuid.UUID(id).String()
}

// Ticket records an approved asset access request. A worker redeems it once,
// before it expires, and opens a session with it.
type Ticket struct {
	ID        TicketID
	AssetID   AssetID
	UserID    UserID
	CreatedAt time.Time
	ExpiresAt time.Time
	// PreparedTarget is the SSH configuration captured when the worker redeemed the ticket.
	PreparedTarget SSHTarget
	// Version holds the row version set by the store.
	Version uint32
}

// TicketReadWriter belongs to a Unit. It records writes that run at Commit.
type TicketReadWriter interface {
	// Add records the insert of ticket.
	Add(ticket *Ticket)
	// Redeem records that the ticket with the ID is redeemed at now for the
	// access session sessionID. At Commit it fills redeemed with the ticket.
	// Commit returns ErrTicketNotRedeemable if there is no such
	// ticket, if it expires at now or earlier, or if it was redeemed before.
	Redeem(id TicketID, sessionID AccessSessionID, now time.Time, redeemed *Ticket)
	// IssueCredential records that the credential for the access session
	// sessionID is issued at now. At Commit it fills ticket with the ticket
	// that opened the session. Commit returns ErrAccessSessionNotFound if
	// no ticket was redeemed for the session, if the ticket expires at now
	// or earlier, if the credential was issued before, or if the prepared
	// endpoint revision no longer matches the asset.
	IssueCredential(sessionID AccessSessionID, now time.Time, ticket *Ticket)
}
