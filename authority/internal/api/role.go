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

// Roles creates and lists roles.
type Roles interface {
	Create(
		ctx context.Context,
		signedInUserID model.UserID,
		projectName string,
		roleName string,
		permissions model.ProjectPermissions,
		assetRules []model.AssetRule,
	) (*model.Role, error)
	List(ctx context.Context, projectName string) ([]*model.Role, error)
}

// RoleService creates and lists roles.
type RoleService struct {
	roles Roles
}

// NewRoleService returns a RoleService.
func NewRoleService(roles Roles) *RoleService {
	return &RoleService{roles: roles}
}

// CreateRole creates a role in a project and returns it.
func (s *RoleService) CreateRole(
	ctx context.Context,
	req *connect.Request[authorityv1.CreateRoleRequest],
) (*connect.Response[authorityv1.CreateRoleResponse], error) {
	loginSession, err := loginSessionFromContext(ctx)
	if err != nil {
		return nil, clientError(service.ErrNotSignedIn)
	}

	rules, err := assetRules(req.Msg.GetAssetRules())
	if err != nil {
		return nil, err
	}

	role, err := s.roles.Create(
		ctx,
		loginSession.UserID,
		req.Msg.GetProjectName(),
		req.Msg.GetName(),
		permissions(req.Msg.GetPermissions()),
		rules,
	)
	if err != nil {
		return nil, clientError(err)
	}

	response, err := newCreateRoleResponse(role)
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(response), nil
}

// ListRoles returns every role of a project.
func (s *RoleService) ListRoles(
	ctx context.Context,
	req *connect.Request[authorityv1.ListRolesRequest],
) (*connect.Response[authorityv1.ListRolesResponse], error) {
	roles, err := s.roles.List(ctx, req.Msg.GetProjectName())
	if err != nil {
		return nil, clientError(err)
	}

	messages := make([]*authorityv1.ListRolesResponse_Role, 0, len(roles))

	for _, role := range roles {
		message, err := newListedRole(role)
		if err != nil {
			return nil, err
		}

		messages = append(messages, message)
	}

	return connect.NewResponse(&authorityv1.ListRolesResponse{Roles: messages}), nil
}

func permissions(message *authorityv1.ProjectPermissions) model.ProjectPermissions {
	return model.ProjectPermissions{
		CreateRoles:       message.GetCreateRoles(),
		Escalate:          message.GetEscalate(),
		CreateBindings:    message.GetCreateBindings(),
		Bind:              message.GetBind(),
		CreateAssets:      message.GetCreateAssets(),
		UpdateAssetLabels: message.GetUpdateAssetLabels(),
	}
}

func assetRules(messages []*authorityv1.CreateRoleRequest_AssetRule) ([]model.AssetRule, error) {
	rules := make([]model.AssetRule, 0, len(messages))

	for _, message := range messages {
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

		rules = append(rules, model.AssetRule{
			LabelSelector: &model.LabelSelector{MatchLabels: labelSelector.GetMatchLabels()},
		})
	}

	return rules, nil
}

func newCreateRoleResponse(role *model.Role) (*authorityv1.CreateRoleResponse, error) {
	matchLabelsOfRules, err := assetRuleMatchLabels(role)
	if err != nil {
		return nil, err
	}

	rules := make([]*authorityv1.CreateRoleResponse_AssetRule, 0, len(matchLabelsOfRules))

	for _, matchLabels := range matchLabelsOfRules {
		rules = append(rules, &authorityv1.CreateRoleResponse_AssetRule{
			LabelSelector: &authorityv1.CreateRoleResponse_LabelSelector{MatchLabels: matchLabels},
		})
	}

	return &authorityv1.CreateRoleResponse{
		Id:          role.ID.String(),
		ProjectId:   role.ProjectID.String(),
		Name:        role.Name,
		Permissions: newProjectPermissions(role.Permissions),
		AssetRules:  rules,
	}, nil
}

func newListedRole(role *model.Role) (*authorityv1.ListRolesResponse_Role, error) {
	matchLabelsOfRules, err := assetRuleMatchLabels(role)
	if err != nil {
		return nil, err
	}

	rules := make([]*authorityv1.ListRolesResponse_AssetRule, 0, len(matchLabelsOfRules))

	for _, matchLabels := range matchLabelsOfRules {
		rules = append(rules, &authorityv1.ListRolesResponse_AssetRule{
			LabelSelector: &authorityv1.ListRolesResponse_LabelSelector{MatchLabels: matchLabels},
		})
	}

	return &authorityv1.ListRolesResponse_Role{
		Id:          role.ID.String(),
		ProjectId:   role.ProjectID.String(),
		Name:        role.Name,
		Permissions: newProjectPermissions(role.Permissions),
		AssetRules:  rules,
	}, nil
}

func assetRuleMatchLabels(role *model.Role) ([]map[string]string, error) {
	matchLabelsOfRules := make([]map[string]string, 0, len(role.AssetRules))

	for _, rule := range role.AssetRules {
		if rule.LabelSelector == nil {
			return nil, fmt.Errorf("role %s has an asset rule without a label selector", role.ID)
		}

		matchLabelsOfRules = append(matchLabelsOfRules, rule.LabelSelector.MatchLabels)
	}

	return matchLabelsOfRules, nil
}

func newProjectPermissions(granted model.ProjectPermissions) *authorityv1.ProjectPermissions {
	return &authorityv1.ProjectPermissions{
		CreateRoles:       granted.CreateRoles,
		Escalate:          granted.Escalate,
		CreateBindings:    granted.CreateBindings,
		Bind:              granted.Bind,
		CreateAssets:      granted.CreateAssets,
		UpdateAssetLabels: granted.UpdateAssetLabels,
	}
}
