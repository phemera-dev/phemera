package service

import (
	"context"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

// ProjectFinder finds a project by its name.
type ProjectFinder interface {
	// FindByName returns the project with the name or model.ErrProjectNotFound.
	FindByName(ctx context.Context, name string) (*model.Project, error)
}

// RoleLister lists the roles of a project.
type RoleLister interface {
	// ListForProjectID orders the roles by name.
	ListForProjectID(ctx context.Context, projectID model.ProjectID) ([]*model.Role, error)
}

// Roles creates and lists roles.
type Roles struct {
	authorizer *Authorizer
	projects   ProjectFinder
	roles      RoleLister
	units      model.UnitFactory
}

// NewRoles returns Roles that check permissions with authorizer, find
// projects in projects, list roles from roles and write in units of work from
// units.
func NewRoles(authorizer *Authorizer, projects ProjectFinder, roles RoleLister, units model.UnitFactory) *Roles {
	return &Roles{authorizer: authorizer, projects: projects, roles: roles, units: units}
}

// Create creates a role with the name, the permissions and the asset rules in
// the project named projectName and returns it. The signed-in user needs the
// permissions to create roles and to escalate in that project, whatever the
// new role grants. Create returns ErrPermissionDenied without them, also if
// no project has that name, and model.ErrRoleNameTaken if another role of the
// project has the name. It fails for an asset rule that has no label
// selector. The API checks the form of both names and of the labels in the
// asset rules before it calls Create.
func (r *Roles) Create(
	ctx context.Context,
	signedInUserID model.UserID,
	projectName string,
	name string,
	permissions model.ProjectPermissions,
	assetRules []model.AssetRule,
) (*model.Role, error) {
	project, err := r.authorizer.authorizeInProject(ctx, signedInUserID, projectName, canCreateRoles, canEscalate)
	if err != nil {
		return nil, err
	}

	id, err := model.NewRoleID()
	if err != nil {
		return nil, err
	}

	role := &model.Role{ID: id, ProjectID: project.ID, Name: name, Permissions: permissions, AssetRules: assetRules}

	unit := r.units.NewUnit()
	unit.Roles().Add(role)

	err = unit.Commit(ctx)
	if err != nil {
		return nil, err
	}

	return role, nil
}

// List returns the roles of the project named projectName, ordered by name.
// It returns model.ErrProjectNotFound if no project has that name.
func (r *Roles) List(ctx context.Context, projectName string) ([]*model.Role, error) {
	project, err := r.projects.FindByName(ctx, projectName)
	if err != nil {
		return nil, err
	}

	return r.roles.ListForProjectID(ctx, project.ID)
}
