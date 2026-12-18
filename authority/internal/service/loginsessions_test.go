//go:build integration

package service

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/The127/go-clock"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	"github.com/phemera-dev/phemera/internal/secret"
)

type storedToken struct {
	TokenHash []byte
	UserID    [16]byte
	Lifetime  time.Duration
}

var _ = Describe("Issue", func() {
	var (
		pool   *pgxpool.Pool
		data   *store.Store
		userID model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = storetest.New(ctx)
		userID = storetest.AddUser(ctx, data, "alice")
	})

	It("returns a token and stores only its hash", func(ctx SpecContext) {
		token, err := newLoginSessions(data, 12*time.Hour).Issue(ctx, userID)

		Expect(err).NotTo(HaveOccurred())
		Expect(token.Reveal()).To(MatchRegexp(`^[A-Za-z0-9_-]{43}$`))

		hash := sha256.Sum256([]byte(token.Reveal()))
		Expect(storedTokens(ctx, pool)).To(ConsistOf(SatisfyAll(
			HaveField("TokenHash", Equal(hash[:])),
			HaveField("UserID", [16]byte(userID)),
			HaveField("Lifetime", 12*time.Hour),
		)))
	})

	It("returns a new token each time", func(ctx SpecContext) {
		loginSessions := newLoginSessions(data, 12*time.Hour)

		first, err := loginSessions.Issue(ctx, userID)
		Expect(err).NotTo(HaveOccurred())

		second, err := loginSessions.Issue(ctx, userID)
		Expect(err).NotTo(HaveOccurred())

		Expect(second).NotTo(Equal(first))
		Expect(storedTokens(ctx, pool)).To(HaveLen(2))
	})

	It("stores the expiry one lifetime after issuing the token", func(ctx SpecContext) {
		_, err := newLoginSessions(data, time.Second).Issue(ctx, userID)

		Expect(err).NotTo(HaveOccurred())
		Expect(storedTokens(ctx, pool)).To(ConsistOf(HaveField("Lifetime", time.Second)))
	})

	It("deletes the user's expired login sessions", func(ctx SpecContext) {
		_, err := pool.Exec(ctx, `INSERT INTO sessions (id, token_hash, user_id, created_at, expires_at)
			VALUES (gen_random_uuid(), sha256('expired'), $1, now(), now() - interval '1 second')`, userID.String())
		Expect(err).NotTo(HaveOccurred())

		token, err := newLoginSessions(data, 12*time.Hour).Issue(ctx, userID)

		Expect(err).NotTo(HaveOccurred())

		hash := sha256.Sum256([]byte(token.Reveal()))
		Expect(storedTokens(ctx, pool)).To(ConsistOf(HaveField("TokenHash", Equal(hash[:]))))
	})

	It("fails for a user that is gone", func(ctx SpecContext) {
		gone, err := model.NewUserID()
		Expect(err).NotTo(HaveOccurred())

		_, err = newLoginSessions(data, 12*time.Hour).Issue(ctx, gone)

		Expect(err).To(MatchError(model.ErrUserNotFound))
		Expect(storedTokens(ctx, pool)).To(BeEmpty())
	})
})

var _ = Describe("Logout", func() {
	var (
		pool          *pgxpool.Pool
		loginSessions *LoginSessions
		logins        *Logins
		alice         model.UserID
		bob           model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		var data *store.Store

		pool, data = storetest.New(ctx)
		alice = storetest.AddUser(ctx, data, "alice")
		bob = storetest.AddUser(ctx, data, "bob")

		loginSessions = newLoginSessions(data, 12*time.Hour)
		logins = NewLogins(nil, loginSessions)
	})

	issue := func(ctx context.Context, userID model.UserID) secret.String {
		GinkgoHelper()

		token, err := loginSessions.Issue(ctx, userID)
		Expect(err).NotTo(HaveOccurred())

		return token
	}

	loginSessionOf := func(ctx context.Context, token secret.String) model.LoginSession {
		GinkgoHelper()

		loginSession, err := loginSessions.FindByToken(ctx, token)
		Expect(err).NotTo(HaveOccurred())

		return loginSession
	}

	It("revokes only the given login session", func(ctx SpecContext) {
		loginSession := loginSessionOf(ctx, issue(ctx, alice))
		other := issue(ctx, alice)

		err := logins.Logout(ctx, loginSession, false)

		Expect(err).NotTo(HaveOccurred())
		Expect(storedTokens(ctx, pool)).To(ConsistOf(HaveField("TokenHash", Equal(hash(other).Reveal()))))
	})

	It("revokes every token of the user for all login sessions, and no other user's", func(ctx SpecContext) {
		loginSession := loginSessionOf(ctx, issue(ctx, alice))
		issue(ctx, alice)
		bobs := issue(ctx, bob)

		err := logins.Logout(ctx, loginSession, true)

		Expect(err).NotTo(HaveOccurred())
		Expect(storedTokens(ctx, pool)).To(ConsistOf(HaveField("TokenHash", Equal(hash(bobs).Reveal()))))
	})

	DescribeTable("succeeds for a login session that is already revoked",
		func(ctx SpecContext, allLoginSessions bool) {
			loginSession := loginSessionOf(ctx, issue(ctx, alice))
			bobs := issue(ctx, bob)
			Expect(logins.Logout(ctx, loginSession, false)).To(Succeed())

			err := logins.Logout(ctx, loginSession, allLoginSessions)

			Expect(err).NotTo(HaveOccurred())
			Expect(storedTokens(ctx, pool)).To(ConsistOf(HaveField("TokenHash", Equal(hash(bobs).Reveal()))))
		},
		Entry("for one login session", false),
		Entry("for all login sessions", true),
	)
})

var _ = Describe("FindByToken", func() {
	var (
		pool          *pgxpool.Pool
		loginSessions *LoginSessions
		alice         model.UserID
	)

	BeforeEach(func(ctx SpecContext) {
		var data *store.Store

		pool, data = storetest.New(ctx)
		alice = storetest.AddUser(ctx, data, "alice")

		loginSessions = newLoginSessions(data, 12*time.Hour)
	})

	It("returns the login session of the token", func(ctx SpecContext) {
		token, err := loginSessions.Issue(ctx, alice)
		Expect(err).NotTo(HaveOccurred())

		var id [16]byte
		Expect(pool.QueryRow(ctx, "SELECT id FROM sessions").Scan(&id)).To(Succeed())

		loginSession, err := loginSessions.FindByToken(ctx, token)

		Expect(err).NotTo(HaveOccurred())
		Expect(loginSession).To(SatisfyAll(
			HaveField("ID", model.LoginSessionID(id)),
			HaveField("UserID", alice),
		))
	})

	It("refuses an unknown token", func(ctx SpecContext) {
		_, err := loginSessions.Issue(ctx, alice)
		Expect(err).NotTo(HaveOccurred())

		_, err = loginSessions.FindByToken(ctx, secret.New("unknown"))

		Expect(err).To(MatchError(ErrNotSignedIn))
	})

	It("refuses an expired token", func(ctx SpecContext) {
		expired := secret.New("expired")
		_, err := pool.Exec(ctx, `INSERT INTO sessions (id, token_hash, user_id, created_at, expires_at)
			VALUES (gen_random_uuid(), $1, $2, now(), now() - interval '1 second')`, hash(expired).Reveal(), alice.String())
		Expect(err).NotTo(HaveOccurred())

		_, err = loginSessions.FindByToken(ctx, expired)

		Expect(err).To(MatchError(ErrNotSignedIn))
	})
})

func newLoginSessions(data *store.Store, lifetime time.Duration) *LoginSessions {
	return NewLoginSessions(data.LoginSessions(), data, rnd, clock.NewSystemClock(), lifetime)
}

func storedTokens(ctx context.Context, pool *pgxpool.Pool) []storedToken {
	GinkgoHelper()

	rows, err := pool.Query(ctx, "SELECT token_hash, user_id, expires_at - created_at FROM sessions")
	Expect(err).NotTo(HaveOccurred())

	tokens, err := pgx.CollectRows(rows, pgx.RowToStructByPos[storedToken])
	Expect(err).NotTo(HaveOccurred())

	return tokens
}
