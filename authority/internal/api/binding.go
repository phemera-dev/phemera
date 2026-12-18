package api

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

// Bindings creates, lists and deletes bindings.
type Bindings interface {
	Create(
		ctx context.Context,
		signedInUserID model.UserID,
		projectName string,
		roleName string,
		userName string,
	) (*model.BindingWithNames, error)
	List(ctx context.Context, projectName string) ([]*model.BindingWithNames, error)
	Delete(ctx context.Context, signedInUserID model.UserID, projectName string, bindingID model.BindingID) error
}

// BindingService creates, lists and deletes bindings.
type BindingService struct {
	bindings Bindings
}

// NewBindingService returns a BindingService.
func NewBindingService(bindings Bindings) *BindingService {
	return &BindingService{bindings: bindings}
}

// CreateBinding gives a role of a project to a user and returns the binding.
func (s *BindingService) CreateBinding(
	ctx context.Context,
	req *connect.Request[authorityv1.CreateBindingRequest],
) (*connect.Response[authorityv1.CreateBindingResponse], error) {
	loginSession, err := loginSessionFromContext(ctx)
	if err != nil {
		return nil, clientError(service.ErrNotSignedIn)
	}

	binding, err := s.bindings.Create(
		ctx,
		loginSession.UserID,
		req.Msg.GetProjectName(),
		req.Msg.GetRoleName(),
		req.Msg.GetUserName(),
	)
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(newCreateBindingResponse(binding)), nil
}

// ListBindings returns every binding of a project.
func (s *BindingService) ListBindings(
	ctx context.Context,
	req *connect.Request[authorityv1.ListBindingsRequest],
) (*connect.Response[authorityv1.ListBindingsResponse], error) {
	bindings, err := s.bindings.List(ctx, req.Msg.GetProjectName())
	if err != nil {
		return nil, clientError(err)
	}

	messages := make([]*authorityv1.ListBindingsResponse_Binding, 0, len(bindings))
	for _, binding := range bindings {
		messages = append(messages, newListedBinding(binding))
	}

	return connect.NewResponse(&authorityv1.ListBindingsResponse{Bindings: messages}), nil
}

// DeleteBinding deletes a binding of a project.
func (s *BindingService) DeleteBinding(
	ctx context.Context,
	req *connect.Request[authorityv1.DeleteBindingRequest],
) (*connect.Response[authorityv1.DeleteBindingResponse], error) {
	loginSession, err := loginSessionFromContext(ctx)
	if err != nil {
		return nil, clientError(service.ErrNotSignedIn)
	}

	bindingID, err := uuid.Parse(req.Msg.GetBindingId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("binding_id must be a UUID"))
	}

	err = s.bindings.Delete(ctx, loginSession.UserID, req.Msg.GetProjectName(), model.BindingID(bindingID))
	if err != nil {
		return nil, clientError(err)
	}

	return connect.NewResponse(&authorityv1.DeleteBindingResponse{}), nil
}

func newCreateBindingResponse(binding *model.BindingWithNames) *authorityv1.CreateBindingResponse {
	return &authorityv1.CreateBindingResponse{
		Id:        binding.ID.String(),
		ProjectId: binding.ProjectID.String(),
		RoleName:  binding.RoleName,
		UserName:  binding.UserName,
	}
}

func newListedBinding(binding *model.BindingWithNames) *authorityv1.ListBindingsResponse_Binding {
	return &authorityv1.ListBindingsResponse_Binding{
		Id:        binding.ID.String(),
		ProjectId: binding.ProjectID.String(),
		RoleName:  binding.RoleName,
		UserName:  binding.UserName,
	}
}
