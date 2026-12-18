package api

import (
	"context"

	"connectrpc.com/connect"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

// Projects creates and lists projects.
type Projects interface {
	// Create makes the user with creatorUserID the administrator of the new project.
	Create(ctx context.Context, creatorUserID model.UserID, projectName string) (*model.Project, error)
	List(ctx context.Context) ([]*model.Project, error)
}

// ProjectService creates and lists projects.
type ProjectService struct {
	projects Projects
}

// NewProjectService returns a ProjectService.
func NewProjectService(projects Projects) *ProjectService {
	return &ProjectService{projects: projects}
}

// CreateProject creates a project and returns it.
func (s *ProjectService) CreateProject(
	ctx context.Context,
	req *connect.Request[authorityv1.CreateProjectRequest],
) (*connect.Response[authorityv1.CreateProjectResponse], error) {
	loginSession, err := loginSessionFromContext(ctx)
	if err != nil {
		return nil, clientError(service.ErrNotSignedIn)
	}

	project, err := s.projects.Create(ctx, loginSession.UserID, req.Msg.GetName())
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(&authorityv1.CreateProjectResponse{Id: project.ID.String(), Name: project.Name}), nil
}

// ListProjects returns every project.
func (s *ProjectService) ListProjects(
	ctx context.Context,
	_ *connect.Request[authorityv1.ListProjectsRequest],
) (*connect.Response[authorityv1.ListProjectsResponse], error) {
	projects, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}

	messages := make([]*authorityv1.ListProjectsResponse_Project, 0, len(projects))
	for _, project := range projects {
		messages = append(messages, &authorityv1.ListProjectsResponse_Project{
			Id:   project.ID.String(),
			Name: project.Name,
		})
	}

	return connect.NewResponse(&authorityv1.ListProjectsResponse{Projects: messages}), nil
}
