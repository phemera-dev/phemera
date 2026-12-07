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
	// ErrGatewaySessionNotFound means no gateway session with the given ID
	// waits for its credential: there is none, its ticket expired or the
	// credential was issued before.
	ErrGatewaySessionNotFound = errors.New("no session with this ID waits for its credential")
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

// GatewaySessionID identifies the session that a gateway opens with a
// ticket.
type GatewaySessionID uuid.UUID

// NewGatewaySessionID returns the ID for a new gateway session.
func NewGatewaySessionID() (GatewaySessionID, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return GatewaySessionID{}, fmt.Errorf("creating a gateway session ID: %w", err)
	}

	return GatewaySessionID(id), nil
}

// String returns the ID in the form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.
func (id GatewaySessionID) String() string {
	return uuid.UUID(id).String()
}

// Ticket records an approved asset access request. A gateway redeems it once,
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
	// gateway session sessionID. At Commit it fills redeemed with the
	// ticket. Commit returns ErrTicketNotRedeemable if there is no such
	// ticket, if it expires at now or earlier, or if it was redeemed before.
	Redeem(id TicketID, sessionID GatewaySessionID, now time.Time, redeemed *Ticket)
	// IssueCredential records that the credential for the gateway session
	// sessionID is issued at now. At Commit it fills ticket with the ticket
	// that opened the session. Commit returns ErrGatewaySessionNotFound if
	// no ticket was redeemed for the session, if the ticket expires at now
	// or earlier, or if the credential was issued before.
	IssueCredential(sessionID GatewaySessionID, now time.Time, ticket *Ticket)
}
