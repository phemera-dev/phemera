-- +goose Up
CREATE TABLE roles (
    id uuid CONSTRAINT roles_pk PRIMARY KEY,
    project_id uuid NOT NULL CONSTRAINT roles_project_fk REFERENCES projects (id),
    name text NOT NULL CONSTRAINT roles_name_check_not_blank CHECK (btrim(name) <> ''),
    create_roles boolean NOT NULL,
    escalate boolean NOT NULL,
    create_bindings boolean NOT NULL,
    bind boolean NOT NULL,
    create_assets boolean NOT NULL,
    update_asset_labels boolean NOT NULL,
    asset_rules jsonb NOT NULL CONSTRAINT roles_asset_rules_check_is_array CHECK (jsonb_typeof(asset_rules) = 'array')
);

CREATE UNIQUE INDEX roles_name_unique_in_project ON roles (project_id, lower(name));
