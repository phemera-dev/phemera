package service

import (
	"context"
	"errors"
	"slices"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

var (
	// ErrPermissionDenied means the signed-in user lacks a permission that the
	// call needs in the project.
	ErrPermissionDenied = errors.New("permission denied")
	// ErrAssetAccessDenied means no role of the user selects the asset, or
	// the asset doesn't exist.
	ErrAssetAccessDenied = errors.New("access to the asset is denied")
)

// BoundRoleLister lists the roles that bindings give to a user.
type BoundRoleLister interface {
	ListForProjectIDAndUserID(ctx context.Context, projectID model.ProjectID, userID model.UserID) ([]*model.Role, error)
}

// AssetFinder reads an asset by ID.
type AssetFinder interface {
	// FindByID returns the asset or model.ErrAssetNotFound.
	FindByID(ctx context.Context, id model.AssetID) (*model.Asset, error)
}

type assetAccessAuthorizer interface {
	// authorizeAssetAccess returns the asset, or ErrAssetAccessDenied if no
	// role of the user selects the asset or the asset doesn't exist.
	authorizeAssetAccess(ctx context.Context, userID model.UserID, assetID model.AssetID) (*model.Asset, error)
}

// Authorizer checks what the bindings of a project allow a user to do there
// and which of its assets they let the user reach.
type Authorizer struct {
	projects ProjectFinder
	roles    BoundRoleLister
	assets   AssetFinder
}

// NewAuthorizer returns an Authorizer.
func NewAuthorizer(projects ProjectFinder, roles BoundRoleLister, assets AssetFinder) *Authorizer {
	return &Authorizer{projects: projects, roles: roles, assets: assets}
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

// PEP-0003 wants every check to read the asset's current labels and the current bindings.
func (a *Authorizer) authorizeAssetAccess(
	ctx context.Context,
	userID model.UserID,
	assetID model.AssetID,
) (*model.Asset, error) {
	asset, err := a.assets.FindByID(ctx, assetID)
	// A caller without access to an asset must not learn whether the asset exists.
	if errors.Is(err, model.ErrAssetNotFound) {
		return nil, ErrAssetAccessDenied
	}

	if err != nil {
		return nil, err
	}

	roles, err := a.roles.ListForProjectIDAndUserID(ctx, asset.ProjectID, userID)
	if err != nil {
		return nil, err
	}

	if !slices.ContainsFunc(roles, func(role *model.Role) bool { return role.SelectsAsset(asset) }) {
		return nil, ErrAssetAccessDenied
	}

	return asset, nil
}
