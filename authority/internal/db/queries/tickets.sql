-- name: InsertTicket :one
INSERT INTO tickets (id, asset_id, user_id, created_at, expires_at)
VALUES (@id, @asset_id, @user_id, @created_at, @expires_at)
RETURNING xmin;

-- LockTicketAsset and LockSessionAsset hold a shared row lock until the
-- unit commits. The following conditional write sees the latest committed
-- target and cannot race with a concurrent asset update.
-- name: LockTicketAsset :one
SELECT a.id FROM assets AS a JOIN tickets AS t ON a.id = t.asset_id
WHERE t.id = @id
FOR SHARE OF a;

-- name: LockSessionAsset :one
SELECT a.id FROM assets AS a JOIN tickets AS t ON a.id = t.asset_id
WHERE t.session_id = @session_id
FOR SHARE OF a;

-- RedeemTicket redeems the ticket in one statement, so two workers can't
-- both redeem it.
-- name: RedeemTicket :one
UPDATE tickets AS t
SET redeemed_at = @now, session_id = @session_id, prepared_target = a.details,
    prepared_endpoint_revision = a.endpoint_revision
FROM assets AS a
WHERE t.id = @id AND t.redeemed_at IS NULL AND t.expires_at > @now
  AND a.id = t.asset_id AND a.kind = 'ssh'
RETURNING t.id, t.asset_id, t.user_id, t.created_at, t.expires_at, t.xmin, t.prepared_target;

-- IssueSessionCredential marks the credential as issued in one statement, so
-- a session gets it once.
-- name: IssueSessionCredential :one
UPDATE tickets AS t SET credential_issued_at = @now
FROM assets AS a
WHERE t.session_id = @session_id AND t.credential_issued_at IS NULL AND t.expires_at > @now
  AND a.id = t.asset_id AND a.kind = 'ssh' AND a.details = t.prepared_target
  AND a.endpoint_revision = t.prepared_endpoint_revision
RETURNING t.id, t.asset_id, t.user_id, t.created_at, t.expires_at, t.xmin, t.prepared_target;
