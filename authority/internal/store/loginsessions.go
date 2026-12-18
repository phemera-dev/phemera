package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phemera-dev/phemera/authority/internal/db/sqlc"
	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/internal/secret"
)

// LoginSessionReader queries the sessions table on the connection pool.
type LoginSessionReader struct {
	queries *sqlc.Queries
}

// FindActiveByTokenHash returns the login session with the token hash that
// expires after now, or model.ErrLoginSessionNotFound.
func (s *LoginSessionReader) FindActiveByTokenHash(ctx context.Context, tokenHash secret.Bytes, now time.Time) (*model.LoginSession, error) {
	row, err := s.queries.GetActiveSessionByTokenHash(ctx, sqlc.GetActiveSessionByTokenHashParams{
		TokenHash: tokenHash.Reveal(),
		Now:       databaseTime(now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrLoginSessionNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("reading the session: %w", err)
	}

	return &model.LoginSession{
		ID:        model.LoginSessionID(row.ID.Bytes),
		UserID:    model.UserID(row.UserID.Bytes),
		TokenHash: secret.NewBytes(row.TokenHash),
		CreatedAt: row.CreatedAt.Time,
		ExpiresAt: row.ExpiresAt.Time,
		Version:   row.Xmin.Uint32,
	}, nil
}

// LoginSessionReadWriter belongs to a unit of work. It queries like
// LoginSessionReader and records writes, which the unit runs at Commit.
type LoginSessionReadWriter struct {
	LoginSessionReader

	unit *Unit
}

// Add records the insert of loginSession. Commit returns model.ErrUserNotFound
// if the user of the login session is gone.
func (s *LoginSessionReadWriter) Add(loginSession *model.LoginSession) {
	s.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		version, err := queries.InsertSession(ctx, sqlc.InsertSessionParams{
			ID:        databaseID(loginSession.ID),
			UserID:    databaseID(loginSession.UserID),
			TokenHash: loginSession.TokenHash.Reveal(),
			CreatedAt: databaseTime(loginSession.CreatedAt),
			ExpiresAt: databaseTime(loginSession.ExpiresAt),
		})

		switch {
		case isUniqueViolationOf(err, "sessions_token_hash_unique"):
			return errors.New("creating the session: token hash already in use")
		case isForeignKeyViolationOf(err, "sessions_user_fk"):
			return model.ErrUserNotFound
		case err != nil:
			return fmt.Errorf("creating the session: %w", err)
		}

		loginSession.Version = version.Uint32

		return nil
	})
}

// Remove records the delete of loginSession, whatever its version is at
// Commit. A row that is already gone counts as removed.
func (s *LoginSessionReadWriter) Remove(loginSession *model.LoginSession) {
	s.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		err := queries.DeleteSession(ctx, databaseID(loginSession.ID))
		if err != nil {
			return fmt.Errorf("deleting the session: %w", err)
		}

		return nil
	})
}

// RemoveAllForUserID records the delete of every login session of the user,
// whatever their versions are at Commit.
func (s *LoginSessionReadWriter) RemoveAllForUserID(userID model.UserID) {
	s.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		err := queries.DeleteSessionsOfUser(ctx, databaseID(userID))
		if err != nil {
			return fmt.Errorf("deleting the user's sessions: %w", err)
		}

		return nil
	})
}

// RemoveExpiredForUserID records the delete of every login session of the user
// that expires at now or earlier, whatever their versions are at Commit.
func (s *LoginSessionReadWriter) RemoveExpiredForUserID(userID model.UserID, now time.Time) {
	s.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		err := queries.DeleteExpiredSessionsOfUser(ctx, sqlc.DeleteExpiredSessionsOfUserParams{
			UserID: databaseID(userID),
			Now:    databaseTime(now),
		})
		if err != nil {
			return fmt.Errorf("deleting the user's expired sessions: %w", err)
		}

		return nil
	})
}
