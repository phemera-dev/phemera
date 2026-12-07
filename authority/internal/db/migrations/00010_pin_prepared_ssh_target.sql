-- +goose Up
-- Existing prepared sessions have no trusted target snapshot and must start again.
-- Asset details include the credential reference, never its secret value.
ALTER TABLE tickets ADD COLUMN prepared_target jsonb;
