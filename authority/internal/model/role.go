package model

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

var (
	// ErrRoleNotFound means the project has no role with the given ID or
	// name.
	ErrRoleNotFound = errors.New("role not found")
	// ErrRoleNameTaken means another role of the project already has the
	// name. Nothing was written.
	ErrRoleNameTaken = errors.New("the role name is taken")
)

// RoleID identifies a role.
type RoleID uuid.UUID

// NewRoleID returns the ID for a new role.
func NewRoleID() (RoleID, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return RoleID{}, fmt.Errorf("creating a role ID: %w", err)
	}

	return RoleID(id), nil
}

// String returns the ID in the form xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx.
func (id RoleID) String() string {
	return uuid.UUID(id).String()
}

// Role gives its holders permissions in one project.
type Role struct {
	ID          RoleID
	ProjectID   ProjectID
	Name        string
	Permissions ProjectPermissions
	// AssetRules say which assets of the project the holders may reach. An
	// asset that one of the rules selects is enough. Nothing checks them yet
	// when a user connects.
	AssetRules []AssetRule
}

// AssetRule lets the holders of a role reach the assets that it selects.
type AssetRule struct {
	// LabelSelector selects the assets that the rule is about. Nil is not a
	// selector that selects every asset. A rule with a nil selector is
	// incomplete, and the store refuses to write or read it.
	LabelSelector *LabelSelector
}

// LabelSelector selects assets of one project by their labels.
type LabelSelector struct {
	// MatchLabels are the labels that an asset must have, each with the same
	// value, for the selector to select it. A selector without them selects
	// every asset of the project.
	MatchLabels map[string]string
}

// ProjectPermissions says what the holders of a role may do with the roles,
// bindings and assets of its project.
type ProjectPermissions struct {
	// CreateRoles means the holders may create roles in the project.
	CreateRoles bool
	// Escalate means the holders may create roles with permissions that they
	// don't have themselves.
	Escalate bool
	// CreateBindings means the holders may create bindings in the project.
	CreateBindings bool
	// Bind means the holders may bind roles with permissions that they don't
	// have themselves.
	Bind bool
	// CreateAssets means the holders may create assets in the project.
	CreateAssets bool
	// UpdateAssetLabels means the holders may set and change the labels of
	// the project's assets.
	UpdateAssetLabels bool
}

// RoleReadWriter belongs to a Unit. It records writes, which the unit runs at
// Commit.
type RoleReadWriter interface {
	// Add records the insert of role. Commit returns ErrRoleNameTaken if
	// another role of the project has the name, ignoring letter case, and
	// ErrProjectNotFound if the project doesn't exist. It fails for a role
	// with an asset rule that has no label selector.
	Add(role *Role)
}
