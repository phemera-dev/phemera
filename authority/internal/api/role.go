package api

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

// RoleService creates roles.
type RoleService struct {
	roles *service.Roles
}

// NewRoleService returns a RoleService.
func NewRoleService(roles *service.Roles) *RoleService {
	return &RoleService{roles: roles}
}

// CreateRole creates a role in a project and returns it.
func (s *RoleService) CreateRole(
	ctx context.Context,
	req *connect.Request[authorityv1.CreateRoleRequest],
) (*connect.Response[authorityv1.CreateRoleResponse], error) {
	rules, err := assetRules(req.Msg.GetAssetRules())
	if err != nil {
		return nil, err
	}

	role, err := s.roles.Create(ctx, req.Msg.GetProjectName(), req.Msg.GetName(), permissions(req.Msg.GetPermissions()), rules)
	if err != nil {
		return nil, clientError(err)
	}

	response, err := newCreateRoleResponse(role)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(response), nil
}

func permissions(message *authorityv1.ProjectPermissions) model.ProjectPermissions {
	return model.ProjectPermissions{
		CreateRoles:    message.GetCreateRoles(),
		Escalate:       message.GetEscalate(),
		CreateBindings: message.GetCreateBindings(),
		Bind:           message.GetBind(),
	}
}

func assetRules(messages []*authorityv1.CreateRoleRequest_AssetRule) ([]model.AssetRule, error) {
	rules := make([]model.AssetRule, len(messages))

	for i, message := range messages {
		labelSelector := message.GetLabelSelector()
		if labelSelector == nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("an asset rule needs a label selector"))
		}

		// Binary protobuf keeps a field that this version doesn't know as unknown bytes, so the selector looks empty.
		if len(message.ProtoReflect().GetUnknown()) > 0 || len(labelSelector.ProtoReflect().GetUnknown()) > 0 {
			return nil, connect.NewError(
				connect.CodeInvalidArgument,
				errors.New("an asset rule has a field that the authority doesn't know"),
			)
		}

		rules[i] = model.AssetRule{LabelSelector: &model.LabelSelector{MatchLabels: labelSelector.GetMatchLabels()}}
	}

	return rules, nil
}

func newCreateRoleResponse(role *model.Role) (*authorityv1.CreateRoleResponse, error) {
	rules := make([]*authorityv1.CreateRoleResponse_AssetRule, len(role.AssetRules))

	for i, rule := range role.AssetRules {
		if rule.LabelSelector == nil {
			return nil, fmt.Errorf("role %s has an asset rule without a label selector", role.ID)
		}

		rules[i] = &authorityv1.CreateRoleResponse_AssetRule{
			LabelSelector: &authorityv1.CreateRoleResponse_LabelSelector{MatchLabels: rule.LabelSelector.MatchLabels},
		}
	}

	return &authorityv1.CreateRoleResponse{
		Id:        role.ID.String(),
		ProjectId: role.ProjectID.String(),
		Name:      role.Name,
		Permissions: &authorityv1.ProjectPermissions{
			CreateRoles:    role.Permissions.CreateRoles,
			Escalate:       role.Permissions.Escalate,
			CreateBindings: role.Permissions.CreateBindings,
			Bind:           role.Permissions.Bind,
		},
		AssetRules: rules,
	}, nil
}
