package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/The127/go-clock"
	"github.com/The127/go-random"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/internal/secret"
)

const tokenBytes = 32

// LoginSessionFinder finds a login session by the hash of its session token.
type LoginSessionFinder interface {
	// FindActiveByTokenHash returns the login session with the token hash that
	// expires after now, or model.ErrLoginSessionNotFound.
	FindActiveByTokenHash(ctx context.Context, tokenHash secret.Bytes, now time.Time) (*model.LoginSession, error)
}

// LoginSessions issues, looks up and revokes the session tokens that
// signed-in users send with API calls.
type LoginSessions struct {
	loginSessions LoginSessionFinder
	units         model.UnitFactory
	rnd           random.Service
	clk           clock.Service
	lifetime      time.Duration
}

// NewLoginSessions returns LoginSessions that last lifetime from the time on
// clk, with their bytes from rnd. It reads login sessions from loginSessions
// and writes them in units of work from units.
func NewLoginSessions(
	loginSessions LoginSessionFinder,
	units model.UnitFactory,
	rnd random.Service,
	clk clock.Service,
	lifetime time.Duration,
) *LoginSessions {
	return &LoginSessions{loginSessions: loginSessions, units: units, rnd: rnd, clk: clk, lifetime: lifetime}
}

// Issue returns a new token for the user and deletes their expired ones.
func (s *LoginSessions) Issue(ctx context.Context, userID model.UserID) (secret.String, error) {
	id, err := model.NewLoginSessionID()
	if err != nil {
		return secret.String{}, err
	}

	token := secret.New(base64.RawURLEncoding.EncodeToString(s.rnd.Bytes(tokenBytes)))
	now := s.clk.Now()

	unit := s.units.NewUnit()
	unit.LoginSessions().RemoveExpiredForUserID(userID, now)
	unit.LoginSessions().Add(&model.LoginSession{
		ID:        id,
		UserID:    userID,
		TokenHash: hash(token),
		CreatedAt: now,
		ExpiresAt: now.Add(s.lifetime),
	})

	err = unit.Commit(ctx)
	if err != nil {
		return secret.String{}, fmt.Errorf("storing the session token: %w", err)
	}

	return token, nil
}

// FindByToken returns the login session of the token. It returns
// ErrNotSignedIn if the token is unknown or expired.
func (s *LoginSessions) FindByToken(ctx context.Context, token secret.String) (model.LoginSession, error) {
	loginSession, err := s.loginSessions.FindActiveByTokenHash(ctx, hash(token), s.clk.Now())
	if errors.Is(err, model.ErrLoginSessionNotFound) {
		return model.LoginSession{}, fmt.Errorf("%w: unknown or expired token", ErrNotSignedIn)
	}

	if err != nil {
		return model.LoginSession{}, fmt.Errorf("looking up the session token: %w", err)
	}

	return *loginSession, nil
}

// Revoke deletes the token of the login session.
func (s *LoginSessions) Revoke(ctx context.Context, loginSession model.LoginSession) error {
	unit := s.units.NewUnit()
	unit.LoginSessions().Remove(&loginSession)

	err := unit.Commit(ctx)
	if err != nil {
		return fmt.Errorf("revoking a session token: %w", err)
	}

	return nil
}

// RevokeAll deletes every token of the user.
func (s *LoginSessions) RevokeAll(ctx context.Context, userID model.UserID) error {
	unit := s.units.NewUnit()
	unit.LoginSessions().RemoveAllForUserID(userID)

	err := unit.Commit(ctx)
	if err != nil {
		return fmt.Errorf("revoking a user's session tokens: %w", err)
	}

	return nil
}

func hash(token secret.String) secret.Bytes {
	sum := sha256.Sum256([]byte(token.Reveal()))

	return secret.NewBytes(sum[:])
}
