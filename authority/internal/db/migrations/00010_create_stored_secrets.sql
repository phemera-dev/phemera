-- +goose Up
CREATE TABLE stored_secrets (
    engine_name text NOT NULL,
    reference text NOT NULL,
    referenced boolean NOT NULL DEFAULT false,
    written_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT stored_secrets_pk PRIMARY KEY (engine_name, reference)
);

CREATE INDEX stored_secrets_unreferenced_index ON stored_secrets (written_at, engine_name, reference) WHERE NOT referenced;
