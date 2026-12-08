//go:build integration

package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

var _ = Describe("TicketReadWriter", func() {
	var (
		pool   *pgxpool.Pool
		data   *Store
		unit   model.Unit
		ticket model.Ticket
	)

	issuedAt := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	expiresAt := issuedAt.Add(time.Minute)

	BeforeEach(func(ctx SpecContext) {
		var dbPool *pgxpool.Pool

		dbPool, data = newStore(ctx)
		pool = dbPool
		projectID := model.ProjectID{1}
		addProject(ctx, data, projectID, "payments")
		alice := addUser(ctx, data, "alice")
		asset := newSSHAsset(model.AssetID{4}, projectID, "host")
		addAsset(ctx, data, asset)

		ticket = model.Ticket{
			ID:        model.TicketID{5},
			AssetID:   asset.ID,
			UserID:    alice.ID,
			CreatedAt: issuedAt,
			ExpiresAt: expiresAt,
		}
		unit = data.NewUnit()
		unit.Tickets().Add(&ticket)
	})

	Describe("Add", func() {
		It("stores the asset, the user and the times of the ticket", func(ctx SpecContext) {
			Expect(unit.Commit(ctx)).To(Succeed())

			var (
				assetID, userID      string
				createdAt, expiresAt time.Time
			)

			row := pool.QueryRow(ctx, "SELECT asset_id::text, user_id::text, created_at, expires_at FROM tickets WHERE id = $1", ticket.ID.String())
			Expect(row.Scan(&assetID, &userID, &createdAt, &expiresAt)).To(Succeed())
			Expect(assetID).To(Equal(ticket.AssetID.String()))
			Expect(userID).To(Equal(ticket.UserID.String()))
			Expect(createdAt).To(BeTemporally("==", ticket.CreatedAt))
			Expect(expiresAt).To(BeTemporally("==", ticket.ExpiresAt))
		})

		It("sets the ticket version from the inserted row", func(ctx SpecContext) {
			Expect(unit.Commit(ctx)).To(Succeed())

			var xmin pgtype.Uint32

			Expect(pool.QueryRow(ctx, "SELECT xmin FROM tickets WHERE id = $1", ticket.ID.String()).Scan(&xmin)).To(Succeed())
			Expect(xmin.Valid).To(BeTrue())
			Expect(ticket.Version).To(Equal(xmin.Uint32))
		})

		It("rejects a ticket if its asset disappears before commit", func(ctx SpecContext) {
			_, err := pool.Exec(ctx, "DELETE FROM assets WHERE id = $1", ticket.AssetID.String())
			Expect(err).NotTo(HaveOccurred())
			Expect(unit.Commit(ctx)).To(MatchError(model.ErrAssetNotFound))
			Expect(count(ctx, pool, "tickets")).To(Equal(0))
		})

		It("rejects a ticket if its user disappears before commit", func(ctx SpecContext) {
			_, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1", ticket.UserID.String())
			Expect(err).NotTo(HaveOccurred())
			Expect(unit.Commit(ctx)).To(MatchError(model.ErrUserNotFound))
			Expect(count(ctx, pool, "tickets")).To(Equal(0))
		})
	})

	When("the ticket is stored", func() {
		sessionID := model.AccessSessionID{7}

		BeforeEach(func(ctx SpecContext) {
			Expect(unit.Commit(ctx)).To(Succeed())
		})

		redeem := func(ctx SpecContext, id model.TicketID, now time.Time) (model.Ticket, error) {
			var redeemed model.Ticket

			redeeming := data.NewUnit()
			redeeming.Tickets().Redeem(id, sessionID, now, &redeemed)

			err := redeeming.Commit(ctx)

			return redeemed, err
		}

		issue := func(ctx SpecContext, id model.AccessSessionID, now time.Time) (model.Ticket, error) {
			var issued model.Ticket

			issuing := data.NewUnit()
			issuing.Tickets().IssueCredential(id, now, &issued)

			err := issuing.Commit(ctx)

			return issued, err
		}

		Describe("Redeem", func() {
			It("returns the ticket and records the session", func(ctx SpecContext) {
				redeemed, err := redeem(ctx, ticket.ID, issuedAt.Add(time.Second))

				Expect(err).NotTo(HaveOccurred())
				Expect(redeemed.ID).To(Equal(ticket.ID))
				Expect(redeemed.AssetID).To(Equal(ticket.AssetID))
				Expect(redeemed.UserID).To(Equal(ticket.UserID))
				Expect(redeemed.CreatedAt).To(BeTemporally("==", issuedAt))
				Expect(redeemed.ExpiresAt).To(BeTemporally("==", expiresAt))

				var storedSessionID string

				Expect(pool.QueryRow(ctx, "SELECT session_id::text FROM tickets WHERE id = $1", ticket.ID.String()).Scan(&storedSessionID)).To(Succeed())
				Expect(storedSessionID).To(Equal(sessionID.String()))

				var pinned bool

				row := pool.QueryRow(ctx, `SELECT t.prepared_endpoint_revision = a.endpoint_revision
					FROM tickets AS t JOIN assets AS a ON a.id = t.asset_id WHERE t.id = $1`, ticket.ID.String())
				Expect(row.Scan(&pinned)).To(Succeed())
				Expect(pinned).To(BeTrue())
			})

			It("rolls back redemption if the captured target is invalid", func(ctx SpecContext) {
				_, err := pool.Exec(ctx, "UPDATE assets SET details = details - 'port' WHERE id = $1", ticket.AssetID.String())
				Expect(err).NotTo(HaveOccurred())

				_, err = redeem(ctx, ticket.ID, issuedAt)
				Expect(err).To(MatchError(ContainSubstring("reading prepared SSH target")))

				var untouched bool

				row := pool.QueryRow(ctx, `SELECT redeemed_at IS NULL AND session_id IS NULL
					AND prepared_target IS NULL AND prepared_endpoint_revision IS NULL
					FROM tickets WHERE id = $1`, ticket.ID.String())
				Expect(row.Scan(&untouched)).To(Succeed())
				Expect(untouched).To(BeTrue())
			})

			It("redeems a ticket once", func(ctx SpecContext) {
				_, err := redeem(ctx, ticket.ID, issuedAt.Add(time.Second))
				Expect(err).NotTo(HaveOccurred())

				_, err = redeem(ctx, ticket.ID, issuedAt.Add(2*time.Second))

				Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
			})

			It("allows exactly one of two workers to redeem the same ticket", func(ctx SpecContext) {
				start := make(chan struct{})
				results := make(chan error, 2)

				for _, accessSessionID := range []model.AccessSessionID{{7}, {8}} {
					go func() {
						<-start

						var redeemed model.Ticket

						unit := data.NewUnit()
						unit.Tickets().Redeem(ticket.ID, accessSessionID, issuedAt, &redeemed)

						results <- unit.Commit(ctx)
					}()
				}

				close(start)

				first, second := <-results, <-results
				if first != nil {
					first, second = second, first
				}

				Expect(first).To(Succeed())
				Expect(second).To(MatchError(model.ErrTicketNotRedeemable))
			})

			It("refuses an expired ticket", func(ctx SpecContext) {
				_, err := redeem(ctx, ticket.ID, expiresAt)

				Expect(err).To(MatchError(model.ErrTicketNotRedeemable))

				var untouched bool

				row := pool.QueryRow(ctx, `SELECT redeemed_at IS NULL AND session_id IS NULL
					AND prepared_target IS NULL AND prepared_endpoint_revision IS NULL
					FROM tickets WHERE id = $1`, ticket.ID.String())
				Expect(row.Scan(&untouched)).To(Succeed())
				Expect(untouched).To(BeTrue())
			})

			It("refuses a ticket that doesn't exist", func(ctx SpecContext) {
				_, err := redeem(ctx, model.TicketID{9}, issuedAt)

				Expect(err).To(MatchError(model.ErrTicketNotRedeemable))
			})
		})

		Describe("IssueCredential", func() {
			It("refuses a session before its ticket is redeemed", func(ctx SpecContext) {
				_, err := issue(ctx, sessionID, issuedAt.Add(time.Second))

				Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
			})

			When("the ticket is redeemed", func() {
				BeforeEach(func(ctx SpecContext) {
					_, err := redeem(ctx, ticket.ID, issuedAt.Add(time.Second))
					Expect(err).NotTo(HaveOccurred())
				})

				It("returns the session's ticket", func(ctx SpecContext) {
					issued, err := issue(ctx, sessionID, issuedAt.Add(2*time.Second))

					Expect(err).NotTo(HaveOccurred())
					Expect(issued.ID).To(Equal(ticket.ID))
					Expect(issued.AssetID).To(Equal(ticket.AssetID))
				})

				DescribeTable("refuses a change to the prepared target", func(ctx SpecContext, path []string, value string) {
					_, err := pool.Exec(ctx, "UPDATE assets SET details = jsonb_set(details, $2, $3::jsonb) WHERE id = $1",
						ticket.AssetID.String(), path, value)
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(2*time.Second))
					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))

					// Restoring the snapshot must not revive the prepared session.
					_, err = pool.Exec(ctx, `UPDATE assets AS a SET details = t.prepared_target
						FROM tickets AS t WHERE a.id = t.asset_id AND t.id = $1`, ticket.ID.String())
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(3*time.Second))
					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
				},
					Entry("address", []string{"host"}, `"changed.example"`),
					Entry("port", []string{"port"}, "2022"),
					Entry("account", []string{"user_name"}, `"other"`),
					Entry("host key", []string{"host_key"}, `"changed"`),
					Entry("credential engine", []string{"secret", "engine_name"}, `"another-engine"`),
					Entry("credential kind", []string{"secret", "kind"}, `"password"`),
					Entry("credential reference", []string{"secret", "reference"}, `"replacement"`),
				)

				It("refuses a restored target for the old session but allows a new session", func(ctx SpecContext) {
					_, err := pool.Exec(ctx, `UPDATE assets SET details = jsonb_set(details, '{port}', '2022') WHERE id = $1`, ticket.AssetID.String())
					Expect(err).NotTo(HaveOccurred())
					_, err = pool.Exec(ctx, `UPDATE assets SET details = jsonb_set(details, '{port}', '2222') WHERE id = $1`, ticket.AssetID.String())
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(2*time.Second))
					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))

					// A new ticket must pin the current revision, not the old one.
					fresh := model.Ticket{
						ID:        model.TicketID{6},
						AssetID:   ticket.AssetID,
						UserID:    ticket.UserID,
						CreatedAt: issuedAt.Add(3 * time.Second),
						ExpiresAt: expiresAt.Add(3 * time.Second),
					}
					adding := data.NewUnit()
					adding.Tickets().Add(&fresh)
					Expect(adding.Commit(ctx)).To(Succeed())

					freshSessionID := model.AccessSessionID{8}

					var prepared model.Ticket

					redeeming := data.NewUnit()
					redeeming.Tickets().Redeem(fresh.ID, freshSessionID, issuedAt.Add(4*time.Second), &prepared)
					Expect(redeeming.Commit(ctx)).To(Succeed())
					Expect(prepared.PreparedTarget.Port).To(Equal(uint16(2222)))

					claimed, err := issue(ctx, freshSessionID, issuedAt.Add(5*time.Second))
					Expect(err).NotTo(HaveOccurred())
					Expect(claimed.ID).To(Equal(fresh.ID))
					Expect(claimed.PreparedTarget).To(Equal(prepared.PreparedTarget))

					_, err = issue(ctx, sessionID, issuedAt.Add(6*time.Second))
					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
				})

				It("allows metadata edits and no-op target writes", func(ctx SpecContext) {
					_, err := pool.Exec(ctx, `UPDATE assets SET name = 'renamed', labels = '{"environment":"test"}',
						details = details WHERE id = $1`, ticket.AssetID.String())
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(2*time.Second))
					Expect(err).NotTo(HaveOccurred())
				})

				It("refuses a session prepared before endpoint revisions existed", func(ctx SpecContext) {
					_, err := pool.Exec(ctx, "UPDATE tickets SET prepared_endpoint_revision = NULL WHERE id = $1", ticket.ID.String())
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(2*time.Second))
					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
				})

				DescribeTable("serializes credential claims with concurrent target updates", func(ctx SpecContext, commit bool) {
					tx, err := pool.Begin(ctx)
					Expect(err).NotTo(HaveOccurred())

					defer func() { _ = tx.Rollback(ctx) }()

					_, err = tx.Exec(ctx, `UPDATE assets SET details = jsonb_set(details, '{port}', '2022') WHERE id = $1`, ticket.AssetID.String())
					Expect(err).NotTo(HaveOccurred())

					result := make(chan error, 1)

					go func() {
						_, err := issue(ctx, sessionID, issuedAt.Add(2*time.Second))
						result <- err
					}()

					// Observe the database lock rather than relying on a sleep.
					blocker := int64(tx.Conn().PgConn().PID())

					Eventually(ctx, func(ctx context.Context) (bool, error) {
						var waiting bool

						err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
							WHERE datname = current_database() AND $1::bigint = ANY(pg_blocking_pids(pid)))`, blocker).Scan(&waiting)

						return waiting, err
					}).WithTimeout(30 * time.Second).Should(BeTrue())

					if commit {
						Expect(tx.Commit(ctx)).To(Succeed())
						Eventually(ctx, result).WithTimeout(30 * time.Second).Should(Receive(MatchError(model.ErrAccessSessionNotFound)))
					} else {
						Expect(tx.Rollback(ctx)).To(Succeed())
						Eventually(ctx, result).WithTimeout(30 * time.Second).Should(Receive(Succeed()))
					}
				},
					Entry("committed update invalidates the session", true, SpecTimeout(time.Minute)),
					Entry("rolled-back update leaves the session valid", false, SpecTimeout(time.Minute)),
				)

				It("refuses a session prepared before target snapshots existed", func(ctx SpecContext) {
					_, err := pool.Exec(ctx, "UPDATE tickets SET prepared_target = NULL WHERE id = $1", ticket.ID.String())
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(time.Second))
					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
				})

				It("allows exactly one concurrent credential claim", func(ctx SpecContext) {
					start := make(chan struct{})
					results := make(chan error, 2)

					for range 2 {
						go func() {
							<-start

							_, err := issue(ctx, sessionID, issuedAt.Add(2*time.Second))
							results <- err
						}()
					}

					close(start)

					first, second := <-results, <-results
					if first != nil {
						first, second = second, first
					}

					Expect(first).To(Succeed())
					Expect(second).To(MatchError(model.ErrAccessSessionNotFound))
				})

				It("issues the credential once", func(ctx SpecContext) {
					_, err := issue(ctx, sessionID, issuedAt.Add(2*time.Second))
					Expect(err).NotTo(HaveOccurred())

					_, err = issue(ctx, sessionID, issuedAt.Add(3*time.Second))

					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
				})

				It("refuses a session whose ticket expired", func(ctx SpecContext) {
					_, err := issue(ctx, sessionID, expiresAt)

					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
				})

				It("refuses another session", func(ctx SpecContext) {
					_, err := issue(ctx, model.AccessSessionID{8}, issuedAt.Add(2*time.Second))

					Expect(err).To(MatchError(model.ErrAccessSessionNotFound))
				})
			})
		})
	})
})
