package service

import (
	"context"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

// ProjectLister lists projects.
type ProjectLister interface {
	// ListAll returns every project, ordered by name.
	ListAll(ctx context.Context) ([]*model.Project, error)
}

// Projects creates and lists projects.
type Projects struct {
	projects ProjectLister
	units    model.UnitFactory
}

// NewProjects returns Projects that read from projects and write in units of
// work from units.
func NewProjects(projects ProjectLister, units model.UnitFactory) *Projects {
	return &Projects{projects: projects, units: units}
}

// PEP-0003 calls this role the standard project-administrator role.
const projectAdministratorRoleName = "project-administrator"

// Create creates a project with the name and returns it. In the same unit of
// work it creates the role project-administrator in the project, with every
// permission and no asset rules, and gives it to the user with
// creatorUserID. It returns model.ErrProjectNameTaken if another project has
// the name, and model.ErrUserNotFound if the creator doesn't exist. The API
// checks the form of the name before it calls Create.
func (p *Projects) Create(ctx context.Context, creatorUserID model.UserID, name string) (*model.Project, error) {
	projectID, err := model.NewProjectID()
	if err != nil {
		return nil, err
	}

	roleID, err := model.NewRoleID()
	if err != nil {
		return nil, err
	}

	bindingID, err := model.NewBindingID()
	if err != nil {
		return nil, err
	}

	project := &model.Project{ID: projectID, Name: name}

	unit := p.units.NewUnit()
	unit.Projects().Add(project)
	unit.Roles().Add(&model.Role{
		ID:        roleID,
		ProjectID: projectID,
		Name:      projectAdministratorRoleName,
		Permissions: model.ProjectPermissions{
			CreateRoles:       true,
			Escalate:          true,
			CreateBindings:    true,
			Bind:              true,
			CreateAssets:      true,
			UpdateAssetLabels: true,
		},
	})
	unit.Bindings().Add(&model.Binding{ID: bindingID, ProjectID: projectID, RoleID: roleID, UserID: creatorUserID})

	err = unit.Commit(ctx)
	if err != nil {
		return nil, err
	}

	return project, nil
}

// List returns every project, ordered by name.
func (p *Projects) List(ctx context.Context) ([]*model.Project, error) {
	return p.projects.ListAll(ctx)
}
