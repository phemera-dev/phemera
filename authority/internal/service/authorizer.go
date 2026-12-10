package service

import (
	"context"
	"errors"
	"slices"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

// ErrPermissionDenied means the signed-in user lacks a permission that the
// call needs in the project.
var ErrPermissionDenied = errors.New("permission denied")

// BoundRoleLister lists the roles that bindings give to a user.
type BoundRoleLister interface {
	ListForProjectIDAndUserID(ctx context.Context, projectID model.ProjectID, userID model.UserID) ([]*model.Role, error)
}

// Authorizer checks what the bindings of a project allow a user to do there.
type Authorizer struct {
	projects ProjectFinder
	roles    BoundRoleLister
}

// NewAuthorizer returns an Authorizer.
func NewAuthorizer(projects ProjectFinder, roles BoundRoleLister) *Authorizer {
	return &Authorizer{projects: projects, roles: roles}
}

type permission func(model.ProjectPermissions) bool

func canCreateRoles(permissions model.ProjectPermissions) bool { return permissions.CreateRoles }

func canEscalate(permissions model.ProjectPermissions) bool { return permissions.Escalate }

func canCreateBindings(permissions model.ProjectPermissions) bool { return permissions.CreateBindings }

func canBind(permissions model.ProjectPermissions) bool { return permissions.Bind }

func canCreateAssets(permissions model.ProjectPermissions) bool { return permissions.CreateAssets }

func canUpdateAssetLabels(permissions model.ProjectPermissions) bool {
	return permissions.UpdateAssetLabels
}

func (a *Authorizer) authorizeInProject(
	ctx context.Context,
	userID model.UserID,
	projectName string,
	permissions ...permission,
) (*model.Project, error) {
	if len(permissions) == 0 {
		return nil, ErrPermissionDenied
	}

	project, err := a.projects.FindByName(ctx, projectName)
	// A caller without a role in a project must not learn whether the project exists.
	if errors.Is(err, model.ErrProjectNotFound) {
		return nil, ErrPermissionDenied
	}

	if err != nil {
		return nil, err
	}

	roles, err := a.roles.ListForProjectIDAndUserID(ctx, project.ID, userID)
	if err != nil {
		return nil, err
	}

	for _, neededPermission := range permissions {
		if !slices.ContainsFunc(roles, func(role *model.Role) bool { return neededPermission(role.Permissions) }) {
			return nil, ErrPermissionDenied
		}
	}

	return project, nil
}
