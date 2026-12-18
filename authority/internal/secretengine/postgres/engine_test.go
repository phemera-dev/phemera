//go:build integration

package postgres_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/secretengine"
	"github.com/phemera-dev/phemera/authority/internal/secretengine/postgres"
	"github.com/phemera-dev/phemera/internal/secret"
)

var _ = Describe("Engine", func() {
	Describe("Fetch", func() {
		It("returns the value that was stored under the reference", func(ctx SpecContext) {
			engine := newEngine(ctx)
			reference := storeValue(ctx, engine, "a stored value")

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
		It("returns ErrReferenceTaken for a reference that has a value and keeps that value", func(ctx SpecContext) {
			engine := newEngine(ctx)
			reference := storeValue(ctx, engine, "the first value")

			err := engine.Store(ctx, reference, secret.NewBytes([]byte("the second value")))

			Expect(err).To(MatchError(secretengine.ErrReferenceTaken))
			value, err := engine.Fetch(ctx, reference)
			Expect(err).NotTo(HaveOccurred())
			Expect(value.Reveal()).To(Equal([]byte("the first value")))
		})

		It("fails for a reference that isn't a UUID", func(ctx SpecContext) {
			engine := newEngine(ctx)

			err := engine.Store(ctx, "not a UUID", secret.NewBytes([]byte("a stored value")))

			Expect(err).To(MatchError(ContainSubstring("the reference isn't a UUID")))
		})
	})

	Describe("Delete", func() {
		It("removes the value that was stored under the reference", func(ctx SpecContext) {
			engine := newEngine(ctx)
			reference := storeValue(ctx, engine, "a stored value")

			Expect(engine.Delete(ctx, reference)).To(Succeed())

			_, err := engine.Fetch(ctx, reference)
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
})

func newEngine(ctx context.Context) secretengine.Engine {
	GinkgoHelper()

	pool := newPool(ctx)
	Expect(postgres.CreateSchema(ctx, pool)).To(Succeed())

	return postgres.New(pool)
}

func storeValue(ctx context.Context, engine secretengine.Engine, value string) secretengine.Reference {
	GinkgoHelper()

	reference, err := secretengine.NewReference()
	Expect(err).NotTo(HaveOccurred())
	Expect(engine.Store(ctx, reference, secret.NewBytes([]byte(value)))).To(Succeed())

	return reference
}
