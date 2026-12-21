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

// TicketReader reads admission tickets
type TicketReader struct {
	queries *sqlc.Queries
}

// FindRedeemable returns a redeemable ticket
func (t *TicketReader) FindRedeemable(ctx context.Context, id model.TicketID, now time.Time) (model.Ticket, error) {
	row, err := t.queries.FindRedeemableTicket(ctx, sqlc.FindRedeemableTicketParams{
		ID:  databaseID(id),
		Now: databaseTime(now),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Ticket{}, model.ErrTicketNotRedeemable
	}

	if err != nil {
		return model.Ticket{}, fmt.Errorf("reading the ticket: %w", err)
	}

	return ticketFromRow(sqlc.IssueSessionCredentialRow(row)), nil
}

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

// Redeem records an atomic ticket redemption and fills redeemed at Commit.
func (t *TicketReadWriter) Redeem(id model.TicketID, now time.Time, redeemed *model.Ticket) {
	t.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		row, err := queries.RedeemTicket(ctx, sqlc.RedeemTicketParams{
			Now: databaseTime(now),
			ID:  databaseID(id),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrTicketNotRedeemable
		}

		if err != nil {
			return fmt.Errorf("redeeming the ticket: %w", err)
		}

		*redeemed = ticketFromRow(sqlc.IssueSessionCredentialRow(row))

		return nil
	})
}

// IssueCredential records a single-use credential claim and fills ticket at Commit.
func (t *TicketReadWriter) IssueCredential(id model.TicketID, now time.Time, ticket *model.Ticket) {
	t.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		row, err := queries.IssueSessionCredential(ctx, sqlc.IssueSessionCredentialParams{
			Now: databaseTime(now),
			ID:  databaseID(id),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrTicketCredentialUnavailable
		}

		if err != nil {
			return fmt.Errorf("issuing the session's credential: %w", err)
		}

		*ticket = ticketFromRow(row)

		return nil
	})
}

func ticketFromRow(row sqlc.IssueSessionCredentialRow) model.Ticket {
	return model.Ticket{
		ID:        model.TicketID(row.ID.Bytes),
		AssetID:   model.AssetID(row.AssetID.Bytes),
		UserID:    model.UserID(row.UserID.Bytes),
		CreatedAt: row.CreatedAt.Time,
		ExpiresAt: row.ExpiresAt.Time,
		Version:   row.Xmin.Uint32,
	}
}
