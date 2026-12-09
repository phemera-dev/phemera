package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/phemera-dev/phemera/authority/internal/db/sqlc"
	"github.com/phemera-dev/phemera/authority/internal/model"
)

var (
	errAssetRuleWithoutLabelSelector   = errors.New("an asset rule needs a label selector")
	errLabelSelectorWithoutMatchLabels = errors.New("a stored label selector needs the key match_labels")
)

// The asset_rules column stores these keys, so renaming one needs a migration.
type storedAssetRule struct {
	LabelSelector *storedLabelSelector `json:"label_selector"`
}

type storedLabelSelector struct {
	MatchLabels map[string]string `json:"match_labels"`
}

// RoleReader queries the roles table on the connection pool.
type RoleReader struct {
	queries *sqlc.Queries
}

// FindByProjectIDAndName returns the role of the project with the name,
// ignoring letter case, or model.ErrRoleNotFound. It fails for a role whose
// stored asset rules are incomplete or hold a key that it doesn't know.
func (r *RoleReader) FindByProjectIDAndName(ctx context.Context, projectID model.ProjectID, name string) (*model.Role, error) {
	row, err := r.queries.GetRoleByName(ctx, sqlc.GetRoleByNameParams{
		ProjectID: databaseID(projectID),
		Name:      name,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrRoleNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("reading the role: %w", err)
	}

	return roleFromRow(row)
}

// ListForProjectID orders the roles by name, without regard to letter case.
// It fails if the stored asset rules of one of the roles are incomplete or
// hold a key that it doesn't know.
func (r *RoleReader) ListForProjectID(ctx context.Context, projectID model.ProjectID) ([]*model.Role, error) {
	rows, err := r.queries.ListRolesOfProject(ctx, databaseID(projectID))
	if err != nil {
		return nil, fmt.Errorf("reading the roles: %w", err)
	}

	return rolesFromRows(rows)
}

// ListForProjectIDAndUserID returns the roles of the project that a binding
// gives to the user, ordered by name without regard to letter case. It fails
// if the stored asset rules of one of the roles are incomplete or hold a key
// that it doesn't know.
func (r *RoleReader) ListForProjectIDAndUserID(
	ctx context.Context,
	projectID model.ProjectID,
	userID model.UserID,
) ([]*model.Role, error) {
	rows, err := r.queries.ListRolesOfUserInProject(ctx, sqlc.ListRolesOfUserInProjectParams{
		ProjectID: databaseID(projectID),
		UserID:    databaseID(userID),
	})
	if err != nil {
		return nil, fmt.Errorf("reading the roles of the user: %w", err)
	}

	return rolesFromRows(rows)
}

func rolesFromRows(rows []sqlc.Role) ([]*model.Role, error) {
	roles := make([]*model.Role, 0, len(rows))

	for _, row := range rows {
		role, err := roleFromRow(row)
		if err != nil {
			return nil, err
		}

		roles = append(roles, role)
	}

	return roles, nil
}

func roleFromRow(row sqlc.Role) (*model.Role, error) {
	id := model.RoleID(row.ID.Bytes)

	assetRules, err := decodeAssetRules(row.AssetRules)
	if err != nil {
		return nil, fmt.Errorf("reading the asset rules of role %s: %w", id, err)
	}

	return &model.Role{
		ID:        id,
		ProjectID: model.ProjectID(row.ProjectID.Bytes),
		Name:      row.Name,
		Permissions: model.ProjectPermissions{
			CreateRoles:       row.CreateRoles,
			Escalate:          row.Escalate,
			CreateBindings:    row.CreateBindings,
			Bind:              row.Bind,
			CreateAssets:      row.CreateAssets,
			UpdateAssetLabels: row.UpdateAssetLabels,
		},
		AssetRules: assetRules,
	}, nil
}

func decodeAssetRules(encoded []byte) ([]model.AssetRule, error) {
	var stored []storedAssetRule

	decoder := json.NewDecoder(bytes.NewReader(encoded))
	// A later version may store a key that narrows a rule, like the matchExpressions of TEP-0003.
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&stored)
	if err != nil {
		return nil, err
	}

	rules := make([]model.AssetRule, 0, len(stored))

	for _, rule := range stored {
		if rule.LabelSelector == nil {
			return nil, errAssetRuleWithoutLabelSelector
		}

		if rule.LabelSelector.MatchLabels == nil {
			return nil, errLabelSelectorWithoutMatchLabels
		}

		rules = append(rules, model.AssetRule{
			LabelSelector: &model.LabelSelector{MatchLabels: rule.LabelSelector.MatchLabels},
		})
	}

	return rules, nil
}

func encodeAssetRules(rules []model.AssetRule) ([]byte, error) {
	stored := make([]storedAssetRule, 0, len(rules))

	for _, rule := range rules {
		if rule.LabelSelector == nil {
			return nil, errAssetRuleWithoutLabelSelector
		}

		matchLabels := rule.LabelSelector.MatchLabels
		if matchLabels == nil {
			matchLabels = map[string]string{}
		}

		stored = append(stored, storedAssetRule{LabelSelector: &storedLabelSelector{MatchLabels: matchLabels}})
	}

	return json.Marshal(stored)
}

// RoleReadWriter belongs to a unit of work. It records writes, which the unit
// runs at Commit.
type RoleReadWriter struct {
	unit *Unit
}

// Add records the insert of role. Commit returns model.ErrRoleNameTaken if
// another role of the project has the name, ignoring letter case, and
// model.ErrProjectNotFound if the project doesn't exist. It fails for a role
// with an asset rule that has no label selector.
func (r *RoleReadWriter) Add(role *model.Role) {
	r.unit.add(func(ctx context.Context, queries *sqlc.Queries) error {
		encodedAssetRules, err := encodeAssetRules(role.AssetRules)
		if err != nil {
			return fmt.Errorf("creating the role: %w", err)
		}

		err = queries.InsertRole(ctx, sqlc.InsertRoleParams{
			ID:                databaseID(role.ID),
			ProjectID:         databaseID(role.ProjectID),
			Name:              role.Name,
			CreateRoles:       role.Permissions.CreateRoles,
			Escalate:          role.Permissions.Escalate,
			CreateBindings:    role.Permissions.CreateBindings,
			Bind:              role.Permissions.Bind,
			CreateAssets:      role.Permissions.CreateAssets,
			UpdateAssetLabels: role.Permissions.UpdateAssetLabels,
			AssetRules:        encodedAssetRules,
		})

		switch {
		case isUniqueViolationOf(err, "roles_name_unique_in_project"):
			return model.ErrRoleNameTaken
		case isForeignKeyViolationOf(err, "roles_project_fk"):
			return model.ErrProjectNotFound
		case err != nil:
			return fmt.Errorf("creating the role: %w", err)
		default:
			return nil
		}
	})
}
