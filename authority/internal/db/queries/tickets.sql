-- name: InsertTicket :one
INSERT INTO tickets (id, asset_id, user_id, created_at, expires_at)
VALUES (@id, @asset_id, @user_id, @created_at, @expires_at)
RETURNING xmin;

-- RedeemTicket redeems the ticket in one statement, so two workers can't
-- both redeem it.
-- name: RedeemTicket :one
UPDATE tickets AS t
SET redeemed_at = @now, session_id = @session_id, prepared_target = a.details
FROM assets AS a
WHERE t.id = @id AND t.redeemed_at IS NULL AND t.expires_at > @now
  AND a.id = t.asset_id AND a.kind = 'ssh'
RETURNING t.id, t.asset_id, t.user_id, t.created_at, t.expires_at, t.xmin, t.prepared_target;

-- IssueSessionCredential marks the credential as issued in one statement, so
-- a session gets it once. It uses the target captured at redemption without
-- comparing it to the current asset configuration.
-- name: IssueSessionCredential :one
UPDATE tickets AS t SET credential_issued_at = @now
WHERE t.session_id = @session_id AND t.credential_issued_at IS NULL AND t.expires_at > @now
  AND t.prepared_target IS NOT NULL
RETURNING t.id, t.asset_id, t.user_id, t.created_at, t.expires_at, t.xmin, t.prepared_target;
