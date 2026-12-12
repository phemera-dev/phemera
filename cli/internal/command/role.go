package command

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"connectrpc.com/connect"
	"github.com/urfave/cli/v3"

	"github.com/phemera-dev/phemera/cli/internal/connections"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

type permissionsResult struct {
	CreateRoles       bool `json:"createRoles"       yaml:"createRoles"`
	Escalate          bool `json:"escalate"          yaml:"escalate"`
	CreateBindings    bool `json:"createBindings"    yaml:"createBindings"`
	Bind              bool `json:"bind"              yaml:"bind"`
	CreateAssets      bool `json:"createAssets"      yaml:"createAssets"`
	UpdateAssetLabels bool `json:"updateAssetLabels" yaml:"updateAssetLabels"`
}

type labelSelectorResult struct {
	MatchLabels map[string]string `json:"matchLabels" yaml:"matchLabels"`
}

type assetRuleResult struct {
	LabelSelector *labelSelectorResult `json:"labelSelector" yaml:"labelSelector"`
}

type roleResult struct {
	ID          string            `json:"id"          yaml:"id"`
	ProjectID   string            `json:"projectId"   yaml:"projectId"`
	Name        string            `json:"name"        yaml:"name"`
	Permissions permissionsResult `json:"permissions" yaml:"permissions"`
	AssetRules  []assetRuleResult `json:"assetRules"  yaml:"assetRules"`
}

func newRoleResult(response *authorityv1.CreateRoleResponse) roleResult {
	result := roleResult{
		ID:          response.GetId(),
		ProjectID:   response.GetProjectId(),
		Name:        response.GetName(),
		Permissions: newPermissionsResult(response.GetPermissions()),
		AssetRules:  make([]assetRuleResult, 0, len(response.GetAssetRules())),
	}

	for _, rule := range response.GetAssetRules() {
		result.AssetRules = append(result.AssetRules, newAssetRuleResult(rule))
	}

	return result
}

func newPermissionsResult(permissions *authorityv1.ProjectPermissions) permissionsResult {
	return permissionsResult{
		CreateRoles:       permissions.GetCreateRoles(),
		Escalate:          permissions.GetEscalate(),
		CreateBindings:    permissions.GetCreateBindings(),
		Bind:              permissions.GetBind(),
		CreateAssets:      permissions.GetCreateAssets(),
		UpdateAssetLabels: permissions.GetUpdateAssetLabels(),
	}
}

func newAssetRuleResult(rule *authorityv1.CreateRoleResponse_AssetRule) assetRuleResult {
	labelSelector := rule.GetLabelSelector()
	if labelSelector == nil {
		return assetRuleResult{}
	}

	return assetRuleResult{LabelSelector: newLabelSelectorResult(labelSelector.GetMatchLabels())}
}

func newListedAssetRuleResult(rule *authorityv1.ListRolesResponse_AssetRule) assetRuleResult {
	labelSelector := rule.GetLabelSelector()
	if labelSelector == nil {
		return assetRuleResult{}
	}

	return assetRuleResult{LabelSelector: newLabelSelectorResult(labelSelector.GetMatchLabels())}
}

func newLabelSelectorResult(labels map[string]string) *labelSelectorResult {
	matchLabels := map[string]string{}
	maps.Copy(matchLabels, labels)

	return &labelSelectorResult{MatchLabels: matchLabels}
}

func (result roleResult) String() string {
	return quoteIfUnprintable(result.ID) + "\t" + quoteIfUnprintable(result.Name)
}

func (result roleResult) tableRow() []string {
	return []string{
		quoteIfUnprintable(result.ID),
		quoteIfUnprintable(result.Name),
		result.Permissions.text(),
		quoteIfUnprintable(result.assetRulesText()),
	}
}

func (result permissionsResult) text() string {
	granted := make([]string, 0, 6)

	if result.CreateRoles {
		granted = append(granted, "create-roles")
	}

	if result.Escalate {
		granted = append(granted, "escalate")
	}

	if result.CreateBindings {
		granted = append(granted, "create-bindings")
	}

	if result.Bind {
		granted = append(granted, "bind")
	}

	if result.CreateAssets {
		granted = append(granted, "create-assets")
	}

	if result.UpdateAssetLabels {
		granted = append(granted, "update-asset-labels")
	}

	return strings.Join(granted, ",")
}

func (result roleResult) assetRulesText() string {
	rules := make([]string, 0, len(result.AssetRules))
	for _, rule := range result.AssetRules {
		rules = append(rules, rule.text())
	}

	return strings.Join(rules, "; ")
}

func (result assetRuleResult) text() string {
	switch {
	case result.LabelSelector == nil:
		return "missing-selector"
	case len(result.LabelSelector.MatchLabels) == 0:
		return "all-assets"
	default:
		return labelsText(result.LabelSelector.MatchLabels)
	}
}

type rolesResult struct {
	Roles []roleResult `json:"roles" yaml:"roles"`
}

func newRolesResult(roles []*authorityv1.ListRolesResponse_Role) rolesResult {
	result := rolesResult{Roles: make([]roleResult, 0, len(roles))}

	for _, role := range roles {
		listed := roleResult{
			ID:          role.GetId(),
			ProjectID:   role.GetProjectId(),
			Name:        role.GetName(),
			Permissions: newPermissionsResult(role.GetPermissions()),
			AssetRules:  make([]assetRuleResult, 0, len(role.GetAssetRules())),
		}

		for _, rule := range role.GetAssetRules() {
			listed.AssetRules = append(listed.AssetRules, newListedAssetRuleResult(rule))
		}

		result.Roles = append(result.Roles, listed)
	}

	return result
}

func (result rolesResult) String() string {
	if len(result.Roles) == 0 {
		return "No roles in the project. Run `phemera role create` to add one."
	}

	rows := make([][]string, 0, len(result.Roles))
	for _, role := range result.Roles {
		rows = append(rows, role.tableRow())
	}

	return tableText([]string{"ID", "NAME", "PERMISSIONS", "ASSET RULES"}, rows)
}

func roleCommand(store connections.Store) *cli.Command {
	return &cli.Command{
		Name:  "role",
		Usage: "create roles in a project and list them",
		Commands: []*cli.Command{
			{
				Name:      "create",
				Usage:     "create a role in a project and print its ID and name",
				ArgsUsage: "<name>",
				// urfave/cli splits the value of a repeated flag at commas by default.
				DisableSliceFlagSeparator: true,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "project-name",
						Usage:    "name of the project that gets the role",
						Required: true,
					},
					&cli.BoolFlag{
						Name:  "create-roles",
						Usage: "the holders may create roles in the project",
					},
					&cli.BoolFlag{
						Name:  "escalate",
						Usage: "the holders may create roles with permissions that they don't have themselves",
					},
					&cli.BoolFlag{
						Name:  "create-bindings",
						Usage: "the holders may create bindings in the project",
					},
					&cli.BoolFlag{
						Name:  "bind",
						Usage: "the holders may bind roles with permissions that they don't have themselves",
					},
					&cli.BoolFlag{
						Name:  "create-assets",
						Usage: "the holders may create assets in the project",
					},
					&cli.BoolFlag{
						Name:  "update-asset-labels",
						Usage: "the holders may set and change the labels of the project's assets",
					},
					&cli.StringSliceFlag{
						Name: "asset-labels",
						Usage: "an asset rule that selects the assets with all of these labels, as key=value pairs " +
							"separated by commas. Can be given several times, for one rule each",
					},
					&cli.BoolFlag{
						Name:  "all-assets",
						Usage: "an asset rule that selects every asset of the project",
					},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return roleCreate(ctx, cmd, store)
				},
			},
			{
				Name:  "list",
				Usage: "print the ID, the name, the permissions and the asset rules of every role of the project",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "project-name",
						Usage:    "name of the project whose roles are listed",
						Required: true,
					},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return roleList(ctx, cmd, store)
				},
			},
		},
	}
}

func roleList(ctx context.Context, cmd *cli.Command, store connections.Store) error {
	if cmd.Args().Len() != 0 {
		return errors.New("want no arguments")
	}

	clients, connection, err := connectToCurrent(cmd, store)
	if err != nil {
		return err
	}

	response, err := clients.Role().ListRoles(ctx, connect.NewRequest(&authorityv1.ListRolesRequest{
		ProjectName: cmd.String("project-name"),
	}))
	if err != nil {
		return callFailed("listing the roles", connection, err)
	}

	return printResult(cmd, newRolesResult(response.Msg.GetRoles()))
}

func roleCreate(ctx context.Context, cmd *cli.Command, store connections.Store) error {
	if cmd.Args().Len() != 1 {
		return errors.New("want exactly one name")
	}

	assetRules, err := newAssetRules(cmd.StringSlice("asset-labels"), cmd.Bool("all-assets"))
	if err != nil {
		return fmt.Errorf("--asset-labels: %w", err)
	}

	clients, connection, err := connectToCurrent(cmd, store)
	if err != nil {
		return err
	}

	response, err := clients.Role().CreateRole(ctx, connect.NewRequest(&authorityv1.CreateRoleRequest{
		ProjectName: cmd.String("project-name"),
		Name:        cmd.Args().First(),
		Permissions: &authorityv1.ProjectPermissions{
			CreateRoles:       cmd.Bool("create-roles"),
			Escalate:          cmd.Bool("escalate"),
			CreateBindings:    cmd.Bool("create-bindings"),
			Bind:              cmd.Bool("bind"),
			CreateAssets:      cmd.Bool("create-assets"),
			UpdateAssetLabels: cmd.Bool("update-asset-labels"),
		},
		AssetRules: assetRules,
	}))
	if err != nil {
		return callFailed("creating the role", connection, err)
	}

	return printResult(cmd, newRoleResult(response.Msg))
}

func newAssetRules(labelLists []string, allAssets bool) ([]*authorityv1.CreateRoleRequest_AssetRule, error) {
	rules := make([]*authorityv1.CreateRoleRequest_AssetRule, 0, len(labelLists)+1)

	for _, labelList := range labelLists {
		if labelList == "" {
			return nil, errors.New("want at least one label like key=value, or --all-assets for every asset")
		}

		matchLabels, err := parseLabels(strings.Split(labelList, ","))
		if err != nil {
			return nil, err
		}

		rules = append(rules, &authorityv1.CreateRoleRequest_AssetRule{
			LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{MatchLabels: matchLabels},
		})
	}

	if allAssets {
		rules = append(rules, &authorityv1.CreateRoleRequest_AssetRule{
			LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{},
		})
	}

	return rules, nil
}
