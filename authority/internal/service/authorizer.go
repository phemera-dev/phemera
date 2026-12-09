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
	// ListForProjectIDAndUserID returns the roles of the project that a
	// binding gives to the user.
	ListForProjectIDAndUserID(ctx context.Context, projectID model.ProjectID, userID model.UserID) ([]*model.Role, error)
}

// Authorizer checks what the bindings of a project allow a user to do there.
type Authorizer struct {
	projects ProjectFinder
	roles    BoundRoleLister
}

// NewAuthorizer returns an Authorizer that finds projects in projects and the
// roles of a user in roles.
func NewAuthorizer(projects ProjectFinder, roles BoundRoleLister) *Authorizer {
	return &Authorizer{projects: projects, roles: roles}
}

// permission reports whether the permissions of one role include one
// permission.
type permission func(model.ProjectPermissions) bool

func canCreateRoles(held model.ProjectPermissions) bool { return held.CreateRoles }

func canEscalate(held model.ProjectPermissions) bool { return held.Escalate }

func canCreateBindings(held model.ProjectPermissions) bool { return held.CreateBindings }

func canBind(held model.ProjectPermissions) bool { return held.Bind }

func canCreateAssets(held model.ProjectPermissions) bool { return held.CreateAssets }

func canUpdateAssetLabels(held model.ProjectPermissions) bool { return held.UpdateAssetLabels }

// authorizeInProject returns the project named projectName if the user holds
// needed and every permission in alsoNeeded there. The user holds a
// permission if one of the roles that a binding gives them in the project has
// it, so two permissions may come from two roles. It returns
// ErrPermissionDenied otherwise, also for a project that doesn't exist.
func (a *Authorizer) authorizeInProject(
	ctx context.Context,
	userID model.UserID,
	projectName string,
	needed permission,
	alsoNeeded ...permission,
) (*model.Project, error) {
	project, err := a.projects.FindByName(ctx, projectName)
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

	for _, holds := range append([]permission{needed}, alsoNeeded...) {
		if !slices.ContainsFunc(roles, func(role *model.Role) bool { return holds(role.Permissions) }) {
			return nil, ErrPermissionDenied
		}
	}

	return project, nil
}
