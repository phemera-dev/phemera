-- name: InsertTicket :one
INSERT INTO tickets (id, asset_id, user_id, created_at, expires_at)
VALUES (@id, @asset_id, @user_id, @created_at, @expires_at)
RETURNING xmin;

-- RedeemTicket redeems the ticket in one statement, so two gateways can't
-- both redeem it.
-- name: RedeemTicket :one
UPDATE tickets SET redeemed_at = @now, session_id = @session_id
WHERE id = @id AND redeemed_at IS NULL AND expires_at > @now
RETURNING id, asset_id, user_id, created_at, expires_at, xmin;

-- IssueSessionCredential marks the credential as issued in one statement, so
-- a session gets it once.
-- name: IssueSessionCredential :one
UPDATE tickets SET credential_issued_at = @now
WHERE session_id = @session_id AND credential_issued_at IS NULL AND expires_at > @now
RETURNING id, asset_id, user_id, created_at, expires_at, xmin;
