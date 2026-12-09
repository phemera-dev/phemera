package model

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrTicketNotRedeemable means the ticket is unknown, expired or redeemed.
	ErrTicketNotRedeemable = errors.New("the ticket is unknown, expired or already redeemed")
	// ErrAccessSessionNotFound means no session is eligible for a credential claim.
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

// AccessSessionID identifies an asset access session, not a login session.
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

// Ticket is a single-use admission ticket for asset access.
type Ticket struct {
	ID        TicketID
	AssetID   AssetID
	UserID    UserID
	CreatedAt time.Time
	ExpiresAt time.Time
	// PreparedTarget holds the SSH target captured at redemption.
	PreparedTarget SSHTarget
	// Version holds the row version set by the store.
	Version uint32
}

// TicketReadWriter belongs to a Unit. It records writes that run at Commit.
type TicketReadWriter interface {
	// Add records the insert of ticket.
	Add(ticket *Ticket)
	// Redeem consumes an unexpired ticket for sessionID and fills redeemed at Commit.
	// Commit returns ErrTicketNotRedeemable for an unknown, expired or redeemed ticket.
	Redeem(id TicketID, sessionID AccessSessionID, now time.Time, redeemed *Ticket)
	// IssueCredential claims the credential once and fills ticket with the
	// prepared target at Commit.
	// Commit returns ErrAccessSessionNotFound for an unknown or expired session,
	// an already-claimed credential or a missing prepared target.
	IssueCredential(sessionID AccessSessionID, now time.Time, ticket *Ticket)
}
