-- name: InsertTicket :one
INSERT INTO tickets (id, asset_id, user_id, created_at, expires_at)
VALUES (@id, @asset_id, @user_id, @created_at, @expires_at)
RETURNING xmin;

-- name: RedeemTicket :one
UPDATE tickets AS t SET redeemed_at = @now
WHERE t.id = @id AND t.redeemed_at IS NULL AND t.expires_at > @now
RETURNING t.id, t.asset_id, t.user_id, t.created_at, t.expires_at, t.xmin;

-- name: MarkTicketPrepared :execrows
UPDATE tickets SET prepared_at = @now
WHERE id = @id AND redeemed_at IS NOT NULL AND prepared_at IS NULL;

-- name: IssueSessionCredential :one
UPDATE tickets AS t SET credential_issued_at = @now
WHERE t.id = @id AND t.prepared_at IS NOT NULL
  AND t.credential_issued_at IS NULL AND t.expires_at > @now
RETURNING t.id, t.asset_id, t.user_id, t.created_at, t.expires_at, t.xmin;
