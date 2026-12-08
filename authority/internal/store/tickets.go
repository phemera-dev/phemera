package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/phemera-dev/phemera/authority/internal/db/sqlc"
	"github.com/phemera-dev/phemera/authority/internal/model"
)

// TicketReadWriter records ticket writes, which the unit runs at Commit.
type TicketReadWriter struct {
	unit *Unit
}

// Add records the insert of ticket.
func (t *TicketReadWriter) Add(ticket *model.Ticket) {
	t.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		version, err := queries.InsertTicket(ctx, sqlc.InsertTicketParams{
			ID:        databaseID(ticket.ID),
			AssetID:   databaseID(ticket.AssetID),
			UserID:    databaseID(ticket.UserID),
			CreatedAt: databaseTime(ticket.CreatedAt),
			ExpiresAt: databaseTime(ticket.ExpiresAt),
		})
		switch {
		case isForeignKeyViolationOf(err, "tickets_asset_fk"):
			return model.ErrAssetNotFound
		case isForeignKeyViolationOf(err, "tickets_user_fk"):
			return model.ErrUserNotFound
		case err != nil:
			return fmt.Errorf("creating the ticket: %w", err)
		}

		ticket.Version = version.Uint32

		return nil
	})
}

// Redeem records that the ticket with the ID is redeemed at now for the
// access session sessionID. At Commit it fills redeemed with the ticket.
// Commit returns model.ErrTicketNotRedeemable if there is no such ticket, if
// it expires at now or earlier, or if it was redeemed before.
func (t *TicketReadWriter) Redeem(id model.TicketID, sessionID model.AccessSessionID, now time.Time, redeemed *model.Ticket) {
	t.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		_, err := queries.LockTicketAsset(ctx, databaseID(id))
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrTicketNotRedeemable
		}

		if err != nil {
			return fmt.Errorf("locking the ticket's asset: %w", err)
		}

		row, err := queries.RedeemTicket(ctx, sqlc.RedeemTicketParams{
			Now:       databaseTime(now),
			SessionID: databaseID(sessionID),
			ID:        databaseID(id),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrTicketNotRedeemable
		}

		if err != nil {
			return fmt.Errorf("redeeming the ticket: %w", err)
		}

		*redeemed, err = ticketFromRow(sqlc.IssueSessionCredentialRow(row))

		return err
	})
}

// IssueCredential records that the credential for the access session
// sessionID is issued at now. At Commit it fills ticket with the ticket that
// opened the session. Commit returns model.ErrAccessSessionNotFound if no
// ticket was redeemed for the session, if the ticket expires at now or
// earlier, if the credential was issued before, or if the endpoint revision
// no longer matches the one captured at redemption.
func (t *TicketReadWriter) IssueCredential(sessionID model.AccessSessionID, now time.Time, ticket *model.Ticket) {
	t.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		_, err := queries.LockSessionAsset(ctx, databaseID(sessionID))
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrAccessSessionNotFound
		}

		if err != nil {
			return fmt.Errorf("locking the session's asset: %w", err)
		}

		row, err := queries.IssueSessionCredential(ctx, sqlc.IssueSessionCredentialParams{
			Now:       databaseTime(now),
			SessionID: databaseID(sessionID),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrAccessSessionNotFound
		}

		if err != nil {
			return fmt.Errorf("issuing the session's credential: %w", err)
		}

		*ticket, err = ticketFromRow(row)

		return err
	})
}

func ticketFromRow(row sqlc.IssueSessionCredentialRow) (model.Ticket, error) {
	target, err := decodeSSHTarget(row.PreparedTarget)
	if err != nil {
		return model.Ticket{}, fmt.Errorf("reading prepared SSH target: %w", err)
	}

	return model.Ticket{
		ID:             model.TicketID(row.ID.Bytes),
		AssetID:        model.AssetID(row.AssetID.Bytes),
		UserID:         model.UserID(row.UserID.Bytes),
		CreatedAt:      row.CreatedAt.Time,
		ExpiresAt:      row.ExpiresAt.Time,
		Version:        row.Xmin.Uint32,
		PreparedTarget: target,
	}, nil
}
