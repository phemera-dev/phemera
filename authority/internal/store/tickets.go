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

// Redeem records an atomic ticket redemption and fills redeemed at Commit.
func (t *TicketReadWriter) Redeem(id model.TicketID, sessionID model.AccessSessionID, now time.Time, redeemed *model.Ticket) {
	t.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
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

// IssueCredential records a single-use credential claim and fills ticket at Commit.
func (t *TicketReadWriter) IssueCredential(sessionID model.AccessSessionID, now time.Time, ticket *model.Ticket) {
	t.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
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
