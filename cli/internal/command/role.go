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
	CreateRoles    bool `json:"createRoles"    yaml:"createRoles"`
	Escalate       bool `json:"escalate"       yaml:"escalate"`
	CreateBindings bool `json:"createBindings" yaml:"createBindings"`
	Bind           bool `json:"bind"           yaml:"bind"`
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
		ID:        response.GetId(),
		ProjectID: response.GetProjectId(),
		Name:      response.GetName(),
		Permissions: permissionsResult{
			CreateRoles:    response.GetPermissions().GetCreateRoles(),
			Escalate:       response.GetPermissions().GetEscalate(),
			CreateBindings: response.GetPermissions().GetCreateBindings(),
			Bind:           response.GetPermissions().GetBind(),
		},
		AssetRules: make([]assetRuleResult, 0, len(response.GetAssetRules())),
	}

	for _, rule := range response.GetAssetRules() {
		result.AssetRules = append(result.AssetRules, newAssetRuleResult(rule))
	}

	return result
}

func newAssetRuleResult(rule *authorityv1.CreateRoleResponse_AssetRule) assetRuleResult {
	labelSelector := rule.GetLabelSelector()
	if labelSelector == nil {
		return assetRuleResult{}
	}

	matchLabels := map[string]string{}
	maps.Copy(matchLabels, labelSelector.GetMatchLabels())

	return assetRuleResult{LabelSelector: &labelSelectorResult{MatchLabels: matchLabels}}
}

func (result roleResult) String() string {
	return quoteIfUnprintable(result.ID) + "\t" + quoteIfUnprintable(result.Name)
}

func roleCommand(store connections.Store) *cli.Command {
	return &cli.Command{
		Name:  "role",
		Usage: "create roles",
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
		},
	}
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
			CreateRoles:    cmd.Bool("create-roles"),
			Escalate:       cmd.Bool("escalate"),
			CreateBindings: cmd.Bool("create-bindings"),
			Bind:           cmd.Bool("bind"),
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
