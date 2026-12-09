//go:build integration

package postgres_test

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/secretengine/postgres"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

var _ = Describe("Engine", func() {
	Describe("Fetch", func() {
		It("returns the value that was stored under the reference", func(ctx SpecContext) {
			engine := newEngine(ctx)
			reference, err := engine.Store(ctx, secret.NewBytes([]byte("a stored value")))
			Expect(err).NotTo(HaveOccurred())

			value, err := engine.Fetch(ctx, reference)

			Expect(err).NotTo(HaveOccurred())
			Expect(value.Reveal()).To(Equal([]byte("a stored value")))
		})

		It("returns ErrNotFound for a reference that has no value", func(ctx SpecContext) {
			engine := newEngine(ctx)

			_, err := engine.Fetch(ctx, "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13")

			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})

		It("returns ErrNotFound for a reference that isn't a UUID", func(ctx SpecContext) {
			engine := newEngine(ctx)

			_, err := engine.Fetch(ctx, "not a UUID")

			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})
	})

	Describe("Store", func() {
		It("returns a different reference each time it stores the same value", func(ctx SpecContext) {
			engine := newEngine(ctx)

			first, err := engine.Store(ctx, secret.NewBytes([]byte("a stored value")))
			Expect(err).NotTo(HaveOccurred())
			second, err := engine.Store(ctx, secret.NewBytes([]byte("a stored value")))
			Expect(err).NotTo(HaveOccurred())

			Expect(second).NotTo(Equal(first))
		})
	})

	Describe("Delete", func() {
		It("removes the value that was stored under the reference", func(ctx SpecContext) {
			engine := newEngine(ctx)
			reference, err := engine.Store(ctx, secret.NewBytes([]byte("a stored value")))
			Expect(err).NotTo(HaveOccurred())

			Expect(engine.Delete(ctx, reference)).To(Succeed())

			_, err = engine.Fetch(ctx, reference)
			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})

		It("returns ErrNotFound for a reference that has no value", func(ctx SpecContext) {
			engine := newEngine(ctx)

			err := engine.Delete(ctx, "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13")

			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})

		It("returns ErrNotFound for a reference that isn't a UUID", func(ctx SpecContext) {
			engine := newEngine(ctx)

			err := engine.Delete(ctx, "not a UUID")

			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})
	})

	Describe("DeleteStoredBefore", func() {
		var (
			pool   *pgxpool.Pool
			engine *postgres.Engine
			before time.Time
		)

		BeforeEach(func(ctx SpecContext) {
			pool = newPool(ctx)
			Expect(postgres.CreateSchema(ctx, pool)).To(Succeed())
			engine = postgres.New(pool)
			before = time.Date(2026, time.November, 26, 12, 0, 0, 0, time.UTC)
		})

		It("removes a value that was stored before the time", func(ctx SpecContext) {
			reference := storeAt(ctx, pool, engine, before.Add(-time.Second))

			removed, err := engine.DeleteStoredBefore(ctx, before, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(Equal(1))

			_, err = engine.Fetch(ctx, reference)
			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})

		It("keeps a value that was stored at the time", func(ctx SpecContext) {
			reference := storeAt(ctx, pool, engine, before)

			removed, err := engine.DeleteStoredBefore(ctx, before, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(BeZero())

			_, err = engine.Fetch(ctx, reference)
			Expect(err).NotTo(HaveOccurred())
		})

		It("takes a value that it stores for stored now", func(ctx SpecContext) {
			reference, err := engine.Store(ctx, secret.NewBytes([]byte("a stored value")))
			Expect(err).NotTo(HaveOccurred())

			removed, err := engine.DeleteStoredBefore(ctx, time.Now().Add(-time.Hour), nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(BeZero())

			removed, err = engine.DeleteStoredBefore(ctx, time.Now().Add(time.Hour), nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(Equal(1))

			_, err = engine.Fetch(ctx, reference)
			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})

		It("keeps an earlier value whose reference it is told to keep, and removes the others", func(ctx SpecContext) {
			kept := storeAt(ctx, pool, engine, before.Add(-time.Hour))
			other := storeAt(ctx, pool, engine, before.Add(-time.Hour))

			removed, err := engine.DeleteStoredBefore(ctx, before, []secretengine.Reference{kept})

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(Equal(1))

			_, err = engine.Fetch(ctx, kept)
			Expect(err).NotTo(HaveOccurred())
			_, err = engine.Fetch(ctx, other)
			Expect(err).To(MatchError(secretengine.ErrNotFound))
		})

		It("keeps an earlier value whose reference is written in upper case, as Fetch reads it", func(ctx SpecContext) {
			reference := storeAt(ctx, pool, engine, before.Add(-time.Hour))
			upperCase := secretengine.Reference(strings.ToUpper(string(reference)))

			removed, err := engine.DeleteStoredBefore(ctx, before, []secretengine.Reference{upperCase})

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(BeZero())

			_, err = engine.Fetch(ctx, upperCase)
			Expect(err).NotTo(HaveOccurred())
		})

		It("skips a reference to keep that isn't a UUID", func(ctx SpecContext) {
			kept := storeAt(ctx, pool, engine, before.Add(-time.Hour))

			removed, err := engine.DeleteStoredBefore(ctx, before, []secretengine.Reference{"not a UUID", kept})

			Expect(err).NotTo(HaveOccurred())
			Expect(removed).To(BeZero())
		})
	})
})

func newEngine(ctx context.Context) secretengine.Engine {
	GinkgoHelper()

	pool := newPool(ctx)
	Expect(postgres.CreateSchema(ctx, pool)).To(Succeed())

	return postgres.New(pool)
}

func storeAt(ctx context.Context, pool *pgxpool.Pool, engine *postgres.Engine, storedAt time.Time) secretengine.Reference {
	GinkgoHelper()

	reference, err := engine.Store(ctx, secret.NewBytes([]byte("a stored value")))
	Expect(err).NotTo(HaveOccurred())

	moved, err := pool.Exec(ctx,
		"UPDATE secret_engine.secrets SET created_at = $1 WHERE id = $2", storedAt, string(reference))
	Expect(err).NotTo(HaveOccurred())
	Expect(moved.RowsAffected()).To(BeEquivalentTo(1))

	return reference
}
