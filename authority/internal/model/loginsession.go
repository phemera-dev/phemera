package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/phemera-dev/phemera/internal/secret"
)

// ErrLoginSessionNotFound means no login session that hasn't expired has the
// given token hash.
var ErrLoginSessionNotFound = errors.New("session not found")

// LoginSessionID identifies a login session.
type LoginSessionID uuid.UUID

// NewLoginSessionID returns the ID for a new login session.
func NewLoginSessionID() (LoginSessionID, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return LoginSessionID{}, fmt.Errorf("creating a session ID: %w", err)
	}

	return LoginSessionID(id), nil
}

// String returns the ID in the form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.
func (id LoginSessionID) String() string {
	return uuid.UUID(id).String()
}

// LoginSession is one sign-in of a user.
type LoginSession struct {
	ID     LoginSessionID
	UserID UserID
	// TokenHash is the SHA-256 hash of the session token, as 32 raw bytes.
	TokenHash secret.Bytes
	CreatedAt time.Time
	ExpiresAt time.Time
	// Version changes with every write. The store compares it at Commit.
	Version uint32
}

// LoginSessionReadWriter belongs to a Unit. It reads login sessions right away
// and records writes, which the unit runs at Commit.
type LoginSessionReadWriter interface {
	// FindActiveByTokenHash returns the login session with the token hash that
	// expires after now, or ErrLoginSessionNotFound.
	FindActiveByTokenHash(ctx context.Context, tokenHash secret.Bytes, now time.Time) (*LoginSession, error)
	// Add records the insert of loginSession. Commit returns ErrUserNotFound if
	// the user of the login session is gone.
	Add(loginSession *LoginSession)
	// Remove records the delete of loginSession, also if it changed since it was
	// read. A login session that is already gone counts as removed.
	Remove(loginSession *LoginSession)
	// RemoveAllForUserID records the delete of every login session of the user.
	RemoveAllForUserID(userID UserID)
	// RemoveExpiredForUserID records the delete of every login session of the
	// user that expires at now or earlier.
	RemoveExpiredForUserID(userID UserID, now time.Time)
}
