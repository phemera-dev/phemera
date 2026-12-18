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
	// ErrTicketCredentialUnavailable means the ticket is not eligible for a credential claim.
	ErrTicketCredentialUnavailable = errors.New("the ticket is not eligible for a credential claim")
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

// Ticket is a single-use admission ticket for asset access.
type Ticket struct {
	ID        TicketID
	AssetID   AssetID
	UserID    UserID
	CreatedAt time.Time
	ExpiresAt time.Time
	// Version holds the row version set by the store.
	Version uint32
}

// TicketReadWriter belongs to a Unit. It records writes that run at Commit.
type TicketReadWriter interface {
	// Add records the insert of ticket.
	Add(ticket *Ticket)
	// Redeem consumes an unexpired ticket once and fills redeemed at Commit.
	// Commit returns ErrTicketNotRedeemable if the ticket cannot be redeemed.
	Redeem(id TicketID, now time.Time, redeemed *Ticket)
	// MarkPrepared records once that the preparation of a redeemed ticket
	// succeeded. Commit returns ErrTicketNotRedeemable for any other ticket.
	MarkPrepared(id TicketID, now time.Time)
	// IssueCredential claims a prepared, unexpired ticket's credential once.
	// Commit fills ticket or returns ErrTicketCredentialUnavailable.
	IssueCredential(id TicketID, now time.Time, ticket *Ticket)
}
