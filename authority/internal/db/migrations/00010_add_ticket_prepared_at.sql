-- +goose Up
-- Nobody can claim the credential of a ticket redeemed before this migration.
ALTER TABLE tickets
    -- When the ticket's preparation succeeded.
    ADD COLUMN prepared_at timestamptz,
    ADD CONSTRAINT tickets_prepared_check_redeemed CHECK (prepared_at IS NULL OR redeemed_at IS NOT NULL);
