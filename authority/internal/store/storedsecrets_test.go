//go:build integration

package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

var _ = Describe("StoredSecretWriter", func() {
	var (
		pool *pgxpool.Pool
		data *Store
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = newStore(ctx)
	})

	Describe("Add", func() {
		It("stores a tracking row that nothing refers to, written at the database's time", func(ctx SpecContext) {
			before := databaseNow(ctx, pool)

			addStoredSecret(ctx, data, "engine", "reference")

			var (
				referenced bool
				writtenAt  time.Time
			)

			row := pool.QueryRow(ctx,
				"SELECT referenced, written_at FROM stored_secrets WHERE engine_name = 'engine' AND reference = 'reference'")
			Expect(row.Scan(&referenced, &writtenAt)).To(Succeed())
			Expect(referenced).To(BeFalse())
			Expect(writtenAt).To(BeTemporally(">=", before))
		})

		It("fails for a reference that the engine name already has", func(ctx SpecContext) {
			addStoredSecret(ctx, data, "engine", "reference")

			unit := data.NewUnit()
			unit.StoredSecrets().Add(&model.StoredSecret{EngineName: "engine", Reference: "reference"})

			Expect(unit.Commit(ctx)).To(MatchError(ContainSubstring("tracking the stored secret")))
		})

		It("stores the same reference for another engine name", func(ctx SpecContext) {
			addStoredSecret(ctx, data, "engine", "reference")
			addStoredSecret(ctx, data, "other-engine", "reference")
		})
	})

	Describe("MarkReferenced", func() {
		It("marks the tracking row as referred to", func(ctx SpecContext) {
			addStoredSecret(ctx, data, "engine", "reference")

			unit := data.NewUnit()
			unit.StoredSecrets().MarkReferenced(&model.StoredSecret{EngineName: "engine", Reference: "reference"})

			Expect(unit.Commit(ctx)).To(Succeed())
			Expect(isReferenced(ctx, pool, "engine", "reference")).To(BeTrue())
		})

		It("returns ErrStoredSecretGone for a reference without a tracking row and keeps no other write of the unit", func(ctx SpecContext) {
			unit := data.NewUnit()
			unit.StoredSecrets().Add(&model.StoredSecret{EngineName: "engine", Reference: "added"})
			unit.StoredSecrets().MarkReferenced(&model.StoredSecret{EngineName: "engine", Reference: "missing"})

			Expect(unit.Commit(ctx)).To(MatchError(model.ErrStoredSecretGone))
			Expect(countStoredSecrets(ctx, pool)).To(BeZero())
		})

		It("returns ErrStoredSecretGone for a tracking row that is already referred to", func(ctx SpecContext) {
			addStoredSecret(ctx, data, "engine", "reference")
			markReferenced(ctx, data, "engine", "reference")

			unit := data.NewUnit()
			unit.StoredSecrets().MarkReferenced(&model.StoredSecret{EngineName: "engine", Reference: "reference"})

			Expect(unit.Commit(ctx)).To(MatchError(model.ErrStoredSecretGone))
		})
	})
})

var _ = Describe("UnreferencedSecrets", func() {
	var (
		pool    *pgxpool.Pool
		data    *Store
		secrets *UnreferencedSecrets
	)

	BeforeEach(func(ctx SpecContext) {
		pool, data = newStore(ctx)
		secrets = data.UnreferencedSecrets()
	})

	Describe("ListUnreferenced", func() {
		It("returns the tracking rows that nothing refers to and that are older than the minimum age, oldest first", func(ctx SpecContext) {
			addStoredSecret(ctx, data, "engine", "newer")
			addStoredSecret(ctx, data, "engine", "older")
			addStoredSecret(ctx, data, "engine", "young")
			addStoredSecret(ctx, data, "engine", "referenced")
			markReferenced(ctx, data, "engine", "referenced")
			backdate(ctx, pool, "newer", 2*time.Hour)
			backdate(ctx, pool, "older", 3*time.Hour)
			backdate(ctx, pool, "referenced", 3*time.Hour)

			found, err := secrets.ListUnreferenced(ctx, time.Hour, nil, 10)

			Expect(err).NotTo(HaveOccurred())
			Expect(found).To(HaveExactElements(
				And(HaveField("EngineName", "engine"), HaveField("Reference", "older"), HaveField("WrittenAt", Not(BeZero()))),
				And(HaveField("EngineName", "engine"), HaveField("Reference", "newer")),
			))
		})

		It("returns at most limit rows, and the rows after the one it is given", func(ctx SpecContext) {
			for _, reference := range []string{"a", "b", "c"} {
				addStoredSecret(ctx, data, "engine", reference)
				backdate(ctx, pool, reference, 2*time.Hour)
			}

			first, err := secrets.ListUnreferenced(ctx, time.Hour, nil, 2)
			Expect(err).NotTo(HaveOccurred())
			Expect(first).To(HaveLen(2))

			rest, err := secrets.ListUnreferenced(ctx, time.Hour, &first[1], 2)
			Expect(err).NotTo(HaveOccurred())

			references := []string{}
			for _, stored := range append(first, rest...) {
				references = append(references, stored.Reference)
			}

			Expect(references).To(ConsistOf("a", "b", "c"))
		})
	})

	Describe("DeleteUnreferenced", func() {
		stored := model.StoredSecret{EngineName: "engine", Reference: "reference"}

		BeforeEach(func(ctx SpecContext) {
			addStoredSecret(ctx, data, "engine", "reference")
		})

		It("calls deleteValue, then deletes the tracking row", func(ctx SpecContext) {
			called := false

			deleted, err := secrets.DeleteUnreferenced(ctx, stored, func(context.Context) error {
				called = true

				return nil
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(deleted).To(BeTrue())
			Expect(called).To(BeTrue())
			Expect(countStoredSecrets(ctx, pool)).To(BeZero())
		})

		It("keeps the tracking row and returns the error if deleteValue fails", func(ctx SpecContext) {
			failure := errors.New("the engine failed")

			deleted, err := secrets.DeleteUnreferenced(ctx, stored, func(context.Context) error { return failure })

			Expect(err).To(MatchError(failure))
			Expect(deleted).To(BeFalse())
			Expect(countStoredSecrets(ctx, pool)).To(Equal(1))
		})

		It("calls nothing and keeps the row if something refers to it", func(ctx SpecContext) {
			markReferenced(ctx, data, "engine", "reference")

			deleted, err := secrets.DeleteUnreferenced(ctx, stored, func(context.Context) error {
				Fail("deleteValue was called")

				return nil
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(deleted).To(BeFalse())
			Expect(countStoredSecrets(ctx, pool)).To(Equal(1))
		})

		It("calls nothing for a tracking row that is gone", func(ctx SpecContext) {
			deleted, err := secrets.DeleteUnreferenced(ctx, model.StoredSecret{EngineName: "engine", Reference: "missing"},
				func(context.Context) error {
					Fail("deleteValue was called")

					return nil
				})

			Expect(err).NotTo(HaveOccurred())
			Expect(deleted).To(BeFalse())
		})

		It("makes MarkReferenced wait for it and then fail with ErrStoredSecretGone", func(ctx SpecContext) {
			committed := make(chan error, 1)

			deleted, err := secrets.DeleteUnreferenced(ctx, stored, func(context.Context) error {
				go func() {
					unit := data.NewUnit()
					unit.StoredSecrets().MarkReferenced(&stored)

					committed <- unit.Commit(ctx)
				}()

				Consistently(committed, 300*time.Millisecond).ShouldNot(Receive())

				return nil
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(deleted).To(BeTrue())
			Eventually(committed).Should(Receive(MatchError(model.ErrStoredSecretGone)))
		})

		It("skips a row that another sweep holds", func(ctx SpecContext) {
			_, err := secrets.DeleteUnreferenced(ctx, stored, func(ctx context.Context) error {
				deleted, err := secrets.DeleteUnreferenced(ctx, stored, func(context.Context) error {
					Fail("the second sweep called deleteValue")

					return nil
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(deleted).To(BeFalse())

				return nil
			})

			Expect(err).NotTo(HaveOccurred())
		})
	})
})

func addStoredSecret(ctx context.Context, data *Store, engineName, reference string) {
	GinkgoHelper()

	unit := data.NewUnit()
	unit.StoredSecrets().Add(&model.StoredSecret{EngineName: engineName, Reference: reference})
	Expect(unit.Commit(ctx)).To(Succeed())
}

func markReferenced(ctx context.Context, data *Store, engineName, reference string) {
	GinkgoHelper()

	unit := data.NewUnit()
	unit.StoredSecrets().MarkReferenced(&model.StoredSecret{EngineName: engineName, Reference: reference})
	Expect(unit.Commit(ctx)).To(Succeed())
}

func backdate(ctx context.Context, pool *pgxpool.Pool, reference string, age time.Duration) {
	GinkgoHelper()

	_, err := pool.Exec(ctx, "UPDATE stored_secrets SET written_at = now() - $1::interval WHERE reference = $2", age, reference)
	Expect(err).NotTo(HaveOccurred())
}

func isReferenced(ctx context.Context, pool *pgxpool.Pool, engineName, reference string) bool {
	GinkgoHelper()

	var referenced bool

	row := pool.QueryRow(ctx,
		"SELECT referenced FROM stored_secrets WHERE engine_name = $1 AND reference = $2", engineName, reference)
	Expect(row.Scan(&referenced)).To(Succeed())

	return referenced
}

func countStoredSecrets(ctx context.Context, pool *pgxpool.Pool) int {
	GinkgoHelper()

	var count int

	Expect(pool.QueryRow(ctx, "SELECT count(*) FROM stored_secrets").Scan(&count)).To(Succeed())

	return count
}

func databaseNow(ctx context.Context, pool *pgxpool.Pool) time.Time {
	GinkgoHelper()

	var now time.Time

	Expect(pool.QueryRow(ctx, "SELECT now()").Scan(&now)).To(Succeed())

	return now
}
