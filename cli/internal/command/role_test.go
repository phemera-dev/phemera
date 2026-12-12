package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

func TestRoleResultTextQuotesANameThatATerminalWouldInterpret(t *testing.T) {
	t.Parallel()

	// arrange
	result := roleResult{ID: "1", Name: "a\x1b[2Jb"}

	// act
	text := result.String()

	// assert
	assert.NotContains(t, text, "\x1b")
	assert.Contains(t, text, `"a\x1b[2Jb"`)
}

func TestNewRoleResultTakesEachPermissionFromItsOwnField(t *testing.T) {
	t.Parallel()

	for description, test := range map[string]struct {
		permissions *authorityv1.ProjectPermissions
		want        permissionsResult
	}{
		"none":            {nil, permissionsResult{}},
		"create roles":    {&authorityv1.ProjectPermissions{CreateRoles: true}, permissionsResult{CreateRoles: true}},
		"escalate":        {&authorityv1.ProjectPermissions{Escalate: true}, permissionsResult{Escalate: true}},
		"create bindings": {&authorityv1.ProjectPermissions{CreateBindings: true}, permissionsResult{CreateBindings: true}},
		"bind":            {&authorityv1.ProjectPermissions{Bind: true}, permissionsResult{Bind: true}},
		"create assets":   {&authorityv1.ProjectPermissions{CreateAssets: true}, permissionsResult{CreateAssets: true}},
		"update asset labels": {
			&authorityv1.ProjectPermissions{UpdateAssetLabels: true},
			permissionsResult{UpdateAssetLabels: true},
		},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			result := newRoleResult(&authorityv1.CreateRoleResponse{Permissions: test.permissions})

			// assert
			assert.Equal(t, test.want, result.Permissions)
		})
	}
}

func TestNewRoleResultHoldsTheLabelsToMatchOfEachAssetRule(t *testing.T) {
	t.Parallel()

	// arrange
	response := &authorityv1.CreateRoleResponse{AssetRules: []*authorityv1.CreateRoleResponse_AssetRule{
		{LabelSelector: &authorityv1.CreateRoleResponse_LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
		{LabelSelector: &authorityv1.CreateRoleResponse_LabelSelector{MatchLabels: map[string]string{"team": "payments", "canary": ""}}},
	}}

	// act
	result := newRoleResult(response)

	// assert
	assert.Equal(t, []assetRuleResult{
		{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{"env": "prod"}}},
		{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{"team": "payments", "canary": ""}}},
	}, result.AssetRules)
}

func TestNewRoleResultGivesAnEmptyLabelSelectorAnEmptyMapOfLabelsToMatch(t *testing.T) {
	t.Parallel()

	// arrange
	response := &authorityv1.CreateRoleResponse{AssetRules: []*authorityv1.CreateRoleResponse_AssetRule{
		{LabelSelector: &authorityv1.CreateRoleResponse_LabelSelector{}},
	}}

	// act
	result := newRoleResult(response)

	// assert
	assert.Equal(t, []assetRuleResult{{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{}}}}, result.AssetRules)
}

func TestNewRoleResultGivesAnAssetRuleWithoutALabelSelectorNoLabelSelector(t *testing.T) {
	t.Parallel()

	// arrange
	response := &authorityv1.CreateRoleResponse{AssetRules: []*authorityv1.CreateRoleResponse_AssetRule{{}}}

	// act
	result := newRoleResult(response)

	// assert
	assert.Equal(t, []assetRuleResult{{LabelSelector: nil}}, result.AssetRules)
}

func TestNewRoleResultGivesARoleWithoutAssetRulesAnEmptyList(t *testing.T) {
	t.Parallel()

	// act
	result := newRoleResult(&authorityv1.CreateRoleResponse{})

	// assert
	assert.Equal(t, []assetRuleResult{}, result.AssetRules)
}

func TestNewRolesResultHoldsEachRoleWithItsPermissionsAndAssetRules(t *testing.T) {
	t.Parallel()

	// arrange
	roles := []*authorityv1.ListRolesResponse_Role{
		{Id: "1", ProjectId: "9", Name: "auditor"},
		{
			Id:          "2",
			ProjectId:   "9",
			Name:        "operator",
			Permissions: &authorityv1.ProjectPermissions{CreateRoles: true, Escalate: true, CreateBindings: true, Bind: true},
			AssetRules: []*authorityv1.ListRolesResponse_AssetRule{
				{LabelSelector: &authorityv1.ListRolesResponse_LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
				{LabelSelector: &authorityv1.ListRolesResponse_LabelSelector{}},
				{},
			},
		},
	}

	// act
	result := newRolesResult(roles)

	// assert
	assert.Equal(t, rolesResult{Roles: []roleResult{
		{ID: "1", ProjectID: "9", Name: "auditor", AssetRules: []assetRuleResult{}},
		{
			ID:          "2",
			ProjectID:   "9",
			Name:        "operator",
			Permissions: permissionsResult{CreateRoles: true, Escalate: true, CreateBindings: true, Bind: true},
			AssetRules: []assetRuleResult{
				{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{"env": "prod"}}},
				{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{}}},
				{LabelSelector: nil},
			},
		},
	}}, result)
}

func TestRolesResultTextShowsTheIDTheNameThePermissionsAndTheAssetRulesOfEachRole(t *testing.T) {
	t.Parallel()

	// arrange
	result := rolesResult{Roles: []roleResult{
		{ID: "1", Name: "auditor"},
		{
			ID:          "2",
			Name:        "operator",
			Permissions: permissionsResult{CreateRoles: true, Escalate: true, CreateBindings: true, Bind: true},
			AssetRules: []assetRuleResult{
				{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{"team": "payments", "env": "prod"}}},
				{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{"canary": ""}}},
			},
		},
		{ID: "3", Name: "viewer", Permissions: permissionsResult{Bind: true}},
		{ID: "4", Name: "curator", Permissions: permissionsResult{CreateAssets: true, UpdateAssetLabels: true}},
	}}

	// act
	text := result.String()

	// assert
	assert.Equal(t, "ID  NAME      PERMISSIONS                                 ASSET RULES\n"+
		"1   auditor\n"+
		"2   operator  create-roles,escalate,create-bindings,bind  env=prod,team=payments; canary=\n"+
		"3   viewer    bind\n"+
		"4   curator   create-assets,update-asset-labels", text)
}

func TestRolesResultTextShowsAnAssetRuleWithAnEmptyLabelSelectorAsAllAssets(t *testing.T) {
	t.Parallel()

	// arrange
	result := rolesResult{Roles: []roleResult{{
		ID:         "1",
		Name:       "operator",
		AssetRules: []assetRuleResult{{LabelSelector: &labelSelectorResult{MatchLabels: map[string]string{}}}},
	}}}

	// act
	text := result.String()

	// assert
	assert.Contains(t, text, "all-assets")
}

func TestRolesResultTextShowsAnAssetRuleWithoutALabelSelectorAsMissingSelector(t *testing.T) {
	t.Parallel()

	// arrange
	result := rolesResult{Roles: []roleResult{{ID: "1", Name: "operator", AssetRules: []assetRuleResult{{}}}}}

	// act
	text := result.String()

	// assert
	assert.Equal(t, "ID  NAME      PERMISSIONS  ASSET RULES\n"+
		"1   operator               missing-selector", text)
}

func TestRolesResultTextNamesTheCreateCommandWhenThereAreNoRoles(t *testing.T) {
	t.Parallel()

	// act
	text := newRolesResult(nil).String()

	// assert
	assert.Contains(t, text, "phemera role create")
}

func TestRolesResultTextQuotesWhatATerminalWouldInterpret(t *testing.T) {
	t.Parallel()

	// arrange
	result := rolesResult{Roles: []roleResult{{ID: "1", Name: "a\x1b[2Jb"}}}

	// act
	text := result.String()

	// assert
	assert.NotContains(t, text, "\x1b")
	assert.Contains(t, text, `"a\x1b[2Jb"`)
}

func TestNewAssetRulesMakesOneRuleOfEachListOfLabels(t *testing.T) {
	t.Parallel()

	// act
	rules, err := newAssetRules([]string{"env=prod,example.com/team=payments", "canary="}, false)

	// assert
	require.NoError(t, err)
	require.Len(t, rules, 2)
	assert.Equal(t, map[string]string{"env": "prod", "example.com/team": "payments"}, rules[0].GetLabelSelector().GetMatchLabels())
	assert.Equal(t, map[string]string{"canary": ""}, rules[1].GetLabelSelector().GetMatchLabels())
}

func TestNewAssetRulesMakesARuleWithAnEmptyLabelSelectorForAllAssets(t *testing.T) {
	t.Parallel()

	// act
	rules, err := newAssetRules(nil, true)

	// assert
	require.NoError(t, err)
	require.Len(t, rules, 1)
	require.NotNil(t, rules[0].GetLabelSelector())
	assert.Empty(t, rules[0].GetLabelSelector().GetMatchLabels())
}

func TestNewAssetRulesPutsTheRuleForAllAssetsAfterTheRulesWithLabels(t *testing.T) {
	t.Parallel()

	// act
	rules, err := newAssetRules([]string{"env=prod"}, true)

	// assert
	require.NoError(t, err)
	require.Len(t, rules, 2)
	assert.Equal(t, map[string]string{"env": "prod"}, rules[0].GetLabelSelector().GetMatchLabels())
	assert.Empty(t, rules[1].GetLabelSelector().GetMatchLabels())
}

func TestNewAssetRulesMakesNoRuleWithoutLabelsAndWithoutAllAssets(t *testing.T) {
	t.Parallel()

	// act
	rules, err := newAssetRules(nil, false)

	// assert
	require.NoError(t, err)
	assert.Empty(t, rules)
}

func TestNewAssetRulesRefusesAListOfLabelsThatWouldSelectEveryAssetOrIsNoListOfLabels(t *testing.T) {
	t.Parallel()

	for description, test := range map[string]struct {
		labels  string
		message string
	}{
		"empty":        {"", "want at least one label like key=value, or --all-assets for every asset"},
		"only a comma": {",", `label "" must look like key=value`},
		"no value":     {"env", `label "env" must look like key=value`},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			rules, err := newAssetRules([]string{"team=payments", test.labels}, false)

			// assert
			require.ErrorContains(t, err, test.message)
			assert.Nil(t, rules)
		})
	}
}
