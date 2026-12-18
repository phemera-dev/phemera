//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/db"
	"github.com/phemera-dev/phemera/authority/internal/dbtest"
	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/internal/secret"
)

func TestIntegration(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "store integration")
}

// newStore returns a store on an empty, migrated database, and the pool the
// store uses.
func newStore(ctx context.Context) (*pgxpool.Pool, *Store) {
	GinkgoHelper()

	pool, err := db.Open(ctx, dbtest.NewDatabase())
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(pool.Close)
	Expect(db.Migrate(ctx, pool)).To(Succeed())

	return pool, New(pool)
}

func newUser(name string) *model.User {
	GinkgoHelper()

	id, err := model.NewUserID()
	Expect(err).NotTo(HaveOccurred())

	return &model.User{ID: id, Name: name}
}

// addUser stores a user without a password.
func addUser(ctx context.Context, data *Store, name string) *model.User {
	GinkgoHelper()

	user := newUser(name)

	unit := data.NewUnit()
	unit.Users().Add(user)
	Expect(unit.Commit(ctx)).To(Succeed())

	return user
}

func newLoginSession(userID model.UserID, token string) *model.LoginSession {
	GinkgoHelper()

	id, err := model.NewLoginSessionID()
	Expect(err).NotTo(HaveOccurred())

	return &model.LoginSession{
		ID:        id,
		UserID:    userID,
		TokenHash: tokenHash(token),
		CreatedAt: issuedAt,
		ExpiresAt: issuedAt.Add(loginSessionLifetime),
	}
}

// addLoginSession stores a login session that lasts loginSessionLifetime from issuedAt.
func addLoginSession(ctx context.Context, data *Store, userID model.UserID, token string) *model.LoginSession {
	GinkgoHelper()

	loginSession := newLoginSession(userID, token)

	unit := data.NewUnit()
	unit.LoginSessions().Add(loginSession)
	Expect(unit.Commit(ctx)).To(Succeed())

	return loginSession
}

// tokenHash returns 32 bytes that start with token, because the sessions
// table refuses a hash of another length.
func tokenHash(token string) secret.Bytes {
	var hash [32]byte

	copy(hash[:], token)

	return secret.NewBytes(hash[:])
}

func count(ctx context.Context, pool *pgxpool.Pool, table string) int {
	GinkgoHelper()

	var rows int

	Expect(pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&rows)).To(Succeed())

	return rows
}
