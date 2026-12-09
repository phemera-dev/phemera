package service

import (
	"context"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

// RoleFinder finds a role in a project by the role's name.
type RoleFinder interface {
	// FindByProjectIDAndName ignores letter case and returns
	// model.ErrRoleNotFound if the project has no such role.
	FindByProjectIDAndName(ctx context.Context, projectID model.ProjectID, name string) (*model.Role, error)
}

// BindingReader finds a binding by its ID and lists the bindings of a project.
type BindingReader interface {
	// FindByID returns the binding with the ID, or model.ErrBindingNotFound.
	FindByID(ctx context.Context, id model.BindingID) (*model.Binding, error)
	// ListForProjectID orders the bindings by role name and then by user name.
	ListForProjectID(ctx context.Context, projectID model.ProjectID) ([]*model.BindingWithNames, error)
}

// Bindings creates, lists and deletes bindings.
type Bindings struct {
	authorizer *Authorizer
	projects   ProjectFinder
	roles      RoleFinder
	users      UserFinder
	bindings   BindingReader
	units      model.UnitFactory
}

// NewBindings returns Bindings.
func NewBindings(
	authorizer *Authorizer,
	projects ProjectFinder,
	roles RoleFinder,
	users UserFinder,
	bindings BindingReader,
	units model.UnitFactory,
) *Bindings {
	return &Bindings{
		authorizer: authorizer,
		projects:   projects,
		roles:      roles,
		users:      users,
		bindings:   bindings,
		units:      units,
	}
}

// Create gives a role of a project to the user named userName. The signed-in
// user needs the permissions to create bindings and to bind in that project,
// whatever the role grants. Create returns ErrPermissionDenied without them,
// before it looks up the role or the user, and also if no project has that
// name. It doesn't check the form of the names, because the API has done
// that.
func (b *Bindings) Create(
	ctx context.Context,
	signedInUserID model.UserID,
	projectName string,
	roleName string,
	userName string,
) (*model.BindingWithNames, error) {
	project, err := b.authorizer.authorizeInProject(ctx, signedInUserID, projectName, canCreateBindings, canBind)
	if err != nil {
		return nil, err
	}

	role, err := b.roles.FindByProjectIDAndName(ctx, project.ID, roleName)
	if err != nil {
		return nil, err
	}

	user, err := b.users.FindByName(ctx, userName)
	if err != nil {
		return nil, err
	}

	id, err := model.NewBindingID()
	if err != nil {
		return nil, err
	}

	unit := b.units.NewUnit()
	unit.Bindings().Add(&model.Binding{ID: id, ProjectID: project.ID, RoleID: role.ID, UserID: user.ID})

	err = unit.Commit(ctx)
	if err != nil {
		return nil, err
	}

	return &model.BindingWithNames{ID: id, ProjectID: project.ID, RoleName: role.Name, UserName: user.Name}, nil
}

// List returns the bindings of a project, ordered by role name and then by
// user name.
func (b *Bindings) List(ctx context.Context, projectName string) ([]*model.BindingWithNames, error) {
	project, err := b.projects.FindByName(ctx, projectName)
	if err != nil {
		return nil, err
	}

	return b.bindings.ListForProjectID(ctx, project.ID)
}

// Delete removes a binding from a project. The signed-in user needs the
// permissions to create bindings and to bind in that project, also for their
// own binding. Delete returns ErrPermissionDenied without them, before it
// looks up the binding, and also if no project has that name. It returns
// model.ErrBindingNotFound if the project has no binding with the ID.
func (b *Bindings) Delete(
	ctx context.Context,
	signedInUserID model.UserID,
	projectName string,
	bindingID model.BindingID,
) error {
	project, err := b.authorizer.authorizeInProject(ctx, signedInUserID, projectName, canCreateBindings, canBind)
	if err != nil {
		return err
	}

	binding, err := b.bindings.FindByID(ctx, bindingID)
	if err != nil {
		return err
	}

	// A caller who names one project must not learn which binding IDs exist in another.
	if binding.ProjectID != project.ID {
		return model.ErrBindingNotFound
	}

	unit := b.units.NewUnit()
	unit.Bindings().Remove(binding)

	return unit.Commit(ctx)
}
