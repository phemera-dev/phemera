//go:build integration

package store

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

const loginSessionLifetime = time.Hour

var issuedAt = time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)

var _ = Describe("LoginSessionReader", func() {
	var (
		data  *Store
		alice *model.User
	)

	BeforeEach(func(ctx SpecContext) {
		_, data = newStore(ctx)
		alice = addUser(ctx, data, "alice")
	})

	Describe("FindActiveByTokenHash", func() {
		It("returns the login session of the token hash", func(ctx SpecContext) {
			loginSession := addLoginSession(ctx, data, alice.ID, "token")

			found, err := data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("token"), issuedAt)

			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(SatisfyAll(
				HaveField("ID", loginSession.ID),
				HaveField("UserID", alice.ID),
				HaveField("CreatedAt", BeTemporally("==", issuedAt)),
				HaveField("ExpiresAt", BeTemporally("==", issuedAt.Add(loginSessionLifetime))),
				HaveField("Version", loginSession.Version),
			))
			Expect(found.TokenHash.Reveal()).To(Equal(tokenHash("token").Reveal()))
		})

		It("returns ErrLoginSessionNotFound for a token hash that no login session has", func(ctx SpecContext) {
			addLoginSession(ctx, data, alice.ID, "token")

			_, err := data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("other"), issuedAt)

			Expect(err).To(MatchError(model.ErrLoginSessionNotFound))
		})

		It("returns the login session until just before it expires", func(ctx SpecContext) {
			addLoginSession(ctx, data, alice.ID, "token")

			_, err := data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("token"), issuedAt.Add(loginSessionLifetime-time.Microsecond))

			Expect(err).NotTo(HaveOccurred())
		})

		It("returns ErrLoginSessionNotFound from the time the login session expires", func(ctx SpecContext) {
			addLoginSession(ctx, data, alice.ID, "token")

			_, err := data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("token"), issuedAt.Add(loginSessionLifetime))

			Expect(err).To(MatchError(model.ErrLoginSessionNotFound))
		})
	})
})

var _ = Describe("LoginSessionReadWriter", func() {
	var (
		pool  *pgxpool.Pool
		data  *Store
		alice *model.User
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = newStore(ctx)
		alice = addUser(ctx, data, "alice")
	})

	Describe("Add", func() {
		It("refuses a token hash that another login session has", func(ctx SpecContext) {
			addLoginSession(ctx, data, alice.ID, "token")

			unit := data.NewUnit()
			unit.LoginSessions().Add(newLoginSession(alice.ID, "token"))

			Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("token hash already in use")))
			Expect(count(ctx, pool, "sessions")).To(Equal(1))
		})

		It("doesn't call the token hash in use when another login session has the ID", func(ctx SpecContext) {
			existing := addLoginSession(ctx, data, alice.ID, "token")

			loginSession := newLoginSession(alice.ID, "other")
			loginSession.ID = existing.ID

			unit := data.NewUnit()
			unit.LoginSessions().Add(loginSession)

			err := unit.Commit(ctx)

			Expect(err).To(HaveOccurred())
			Expect(err).NotTo(MatchError(ContainSubstring("token hash already in use")))
		})

		It("returns ErrUserNotFound for a user that is gone", func(ctx SpecContext) {
			unit := data.NewUnit()
			unit.LoginSessions().Add(newLoginSession(newUser("bob").ID, "token"))

			Expect(unit.Commit(ctx)).To(MatchError(model.ErrUserNotFound))
		})
	})

	Describe("Remove", func() {
		It("deletes only the login session", func(ctx SpecContext) {
			loginSession := addLoginSession(ctx, data, alice.ID, "token")
			addLoginSession(ctx, data, alice.ID, "other")

			unit := data.NewUnit()
			unit.LoginSessions().Remove(loginSession)

			Expect(unit.Commit(ctx)).To(Succeed())
			Expect(count(ctx, pool, "sessions")).To(Equal(1))

			_, err := data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("other"), issuedAt)
			Expect(err).NotTo(HaveOccurred())
		})

		It("deletes a login session that changed since it was read", func(ctx SpecContext) {
			loginSession := addLoginSession(ctx, data, alice.ID, "token")
			_, err := pool.Exec(ctx, "UPDATE sessions SET expires_at = expires_at + interval '1 hour'")
			Expect(err).NotTo(HaveOccurred())

			unit := data.NewUnit()
			unit.LoginSessions().Remove(loginSession)

			Expect(unit.Commit(ctx)).To(Succeed())
			Expect(count(ctx, pool, "sessions")).To(Equal(0))
		})

		It("succeeds for a login session that is already gone", func(ctx SpecContext) {
			unit := data.NewUnit()
			unit.LoginSessions().Remove(newLoginSession(alice.ID, "token"))

			Expect(unit.Commit(ctx)).To(Succeed())
		})
	})

	Describe("RemoveAllForUserID", func() {
		It("deletes every login session of the user, and no other user's", func(ctx SpecContext) {
			bob := addUser(ctx, data, "bob")
			addLoginSession(ctx, data, alice.ID, "first")
			addLoginSession(ctx, data, alice.ID, "second")
			addLoginSession(ctx, data, bob.ID, "bobs")

			unit := data.NewUnit()
			unit.LoginSessions().RemoveAllForUserID(alice.ID)

			Expect(unit.Commit(ctx)).To(Succeed())
			Expect(count(ctx, pool, "sessions")).To(Equal(1))

			_, err := data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("bobs"), issuedAt)
			Expect(err).NotTo(HaveOccurred())
		})
	})

	Describe("RemoveExpiredForUserID", func() {
		It("deletes the user's login sessions that expire at the given time or earlier", func(ctx SpecContext) {
			bob := addUser(ctx, data, "bob")
			addLoginSession(ctx, data, alice.ID, "expired")
			addLoginSession(ctx, data, bob.ID, "bobs")

			later := newLoginSession(alice.ID, "active")
			later.ExpiresAt = later.ExpiresAt.Add(time.Microsecond)

			unit := data.NewUnit()
			unit.LoginSessions().Add(later)
			unit.LoginSessions().RemoveExpiredForUserID(alice.ID, issuedAt.Add(loginSessionLifetime))

			Expect(unit.Commit(ctx)).To(Succeed())
			Expect(count(ctx, pool, "sessions")).To(Equal(2))

			_, err := data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("active"), issuedAt)
			Expect(err).NotTo(HaveOccurred())

			_, err = data.LoginSessions().FindActiveByTokenHash(ctx, tokenHash("bobs"), issuedAt)
			Expect(err).NotTo(HaveOccurred())
		})
	})
})
