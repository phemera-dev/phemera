-- +goose Up
-- A ticket from before this migration expired at -infinity, so nobody can
-- redeem it.
ALTER TABLE tickets
    ADD COLUMN created_at timestamptz NOT NULL DEFAULT '-infinity',
    ADD COLUMN expires_at timestamptz NOT NULL DEFAULT '-infinity',
    ADD COLUMN redeemed_at timestamptz,
    -- The gateway session that redeemed the ticket.
    ADD COLUMN session_id uuid CONSTRAINT tickets_session_id_unique UNIQUE,
    -- When a gateway fetched the credential for the session. It can do that
    -- once.
    ADD COLUMN credential_issued_at timestamptz,
    ADD CONSTRAINT tickets_session_check_redeemed CHECK ((redeemed_at IS NULL) = (session_id IS NULL)),
    ADD CONSTRAINT tickets_credential_check_redeemed CHECK (credential_issued_at IS NULL OR redeemed_at IS NOT NULL);
