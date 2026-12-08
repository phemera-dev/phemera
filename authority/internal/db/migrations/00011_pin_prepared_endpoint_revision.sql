-- +goose Up
-- Endpoint revisions track connection configuration, not the row version
-- (xmin) used for optimistic concurrency. Restoring old details must not
-- restore their revision. Metadata-only edits leave the revision unchanged.
ALTER TABLE assets ADD COLUMN endpoint_revision bigint NOT NULL DEFAULT 1
    CONSTRAINT assets_endpoint_revision_positive CHECK (endpoint_revision > 0);

-- Do not backfill prepared sessions: we cannot establish that their target
-- has remained unchanged since preparation. They must start again.
ALTER TABLE tickets ADD COLUMN prepared_endpoint_revision bigint;

-- +goose StatementBegin
CREATE FUNCTION advance_asset_endpoint_revision() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.kind IS DISTINCT FROM OLD.kind OR NEW.details IS DISTINCT FROM OLD.details THEN
        NEW.endpoint_revision := OLD.endpoint_revision + 1;
    ELSE
        NEW.endpoint_revision := OLD.endpoint_revision;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER assets_advance_endpoint_revision
BEFORE UPDATE ON assets
FOR EACH ROW EXECUTE FUNCTION advance_asset_endpoint_revision();
