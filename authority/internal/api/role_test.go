package api

import (
	"fmt"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/phemera-dev/phemera/authority/internal/model"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

func TestCreateRoleRequestAcceptsNamesOfLowercaseLettersDigitsAndDashes(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.CreateRoleRequest{ProjectName: "team-1", Name: "operator-2"})

	// assert
	assert.NoError(t, err)
}

func TestCreateRoleRequestRefusesARoleNameOfAnotherForm(t *testing.T) {
	t.Parallel()

	for description, name := range refusedNames() {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := validationError(t, &authorityv1.CreateRoleRequest{ProjectName: "payments", Name: name})

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.ErrorContains(t, err, "name: must start with a lowercase letter")
		})
	}
}

func TestCreateRoleRequestRefusesAProjectNameOfAnotherForm(t *testing.T) {
	t.Parallel()

	for description, projectName := range refusedNames() {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := validationError(t, &authorityv1.CreateRoleRequest{ProjectName: projectName, Name: "operator"})

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.ErrorContains(t, err, "project_name: must start with a lowercase letter")
		})
	}
}

func TestCreateRoleRequestAcceptsAnAssetRuleWithAnEmptyLabelSelector(t *testing.T) {
	t.Parallel()

	// arrange
	request := createRoleRequestWithLabelSelector(&authorityv1.CreateRoleRequest_LabelSelector{})

	// act
	err := validationError(t, request)

	// assert
	assert.NoError(t, err)
}

func TestCreateRoleRequestRefusesAnAssetRuleWithoutALabelSelector(t *testing.T) {
	t.Parallel()

	// arrange
	request := createRoleRequestWithLabelSelector(nil)

	// act
	err := validationError(t, request)

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "asset_rules[0].label_selector: value is required")
}

func TestCreateRoleRequestAcceptsMatchLabelsOfTheFormOfAssetLabels(t *testing.T) {
	t.Parallel()

	for description, matchLabels := range map[string]map[string]string{
		"plain key":            {"env": "prod"},
		"key with a DNS name":  {"example.com/team": "payments"},
		"empty value":          {"canary": ""},
		"dots and underscores": {"app.kubernetes_io": "v1.2_3"},
		"63 characters":        {strings.Repeat("k", 63): strings.Repeat("v", 63)},
		"DNS name of 253":      {dnsName(253) + "/team": "payments"},
		"64 labels":            numberedLabels(64),
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// arrange
			request := createRoleRequestWithLabelSelector(&authorityv1.CreateRoleRequest_LabelSelector{MatchLabels: matchLabels})

			// act
			err := validationError(t, request)

			// assert
			assert.NoError(t, err)
		})
	}
}

func TestCreateRoleRequestRefusesMatchLabelsOfAnotherFormThanAssetLabels(t *testing.T) {
	t.Parallel()

	for description, matchLabels := range map[string]map[string]string{
		"key with a space":                      {"my env": "prod"},
		"key that starts with a dash":           {"-env": "prod"},
		"empty key":                             {"": "prod"},
		"key with 64 characters":                {strings.Repeat("k", 64): "prod"},
		"key with a DNS label of 64 characters": {strings.Repeat("a", 64) + ".example/team": "payments"},
		"key with a DNS name of 254 characters": {dnsName(254) + "/team": "payments"},
		"key with two slashes":                  {"example.com/team/name": "prod"},
		"value with a space":                    {"env": "pro d"},
		"value with 64 characters":              {"env": strings.Repeat("v", 64)},
		"value with an escape sequence":         {"env": "a\x1b[2Jb"},
		"65 labels":                             numberedLabels(65),
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// arrange
			request := createRoleRequestWithLabelSelector(&authorityv1.CreateRoleRequest_LabelSelector{MatchLabels: matchLabels})

			// act
			err := validationError(t, request)

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.ErrorContains(t, err, "asset_rules[0].label_selector.match_labels")
		})
	}
}

func TestCreateRoleRequestAccepts64AssetRules(t *testing.T) {
	t.Parallel()

	// arrange
	request := createRoleRequestWithAssetRules(64)

	// act
	err := validationError(t, request)

	// assert
	assert.NoError(t, err)
}

func TestCreateRoleRequestRefuses65AssetRules(t *testing.T) {
	t.Parallel()

	// arrange
	request := createRoleRequestWithAssetRules(65)

	// act
	err := validationError(t, request)

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "asset_rules")
}

func TestPermissionsTakesEachPermissionFromItsOwnField(t *testing.T) {
	t.Parallel()

	for description, test := range map[string]struct {
		message *authorityv1.ProjectPermissions
		want    model.ProjectPermissions
	}{
		"no message":      {nil, model.ProjectPermissions{}},
		"create roles":    {&authorityv1.ProjectPermissions{CreateRoles: true}, model.ProjectPermissions{CreateRoles: true}},
		"escalate":        {&authorityv1.ProjectPermissions{Escalate: true}, model.ProjectPermissions{Escalate: true}},
		"create bindings": {&authorityv1.ProjectPermissions{CreateBindings: true}, model.ProjectPermissions{CreateBindings: true}},
		"bind":            {&authorityv1.ProjectPermissions{Bind: true}, model.ProjectPermissions{Bind: true}},
		"create assets":   {&authorityv1.ProjectPermissions{CreateAssets: true}, model.ProjectPermissions{CreateAssets: true}},
		"update asset labels": {
			&authorityv1.ProjectPermissions{UpdateAssetLabels: true},
			model.ProjectPermissions{UpdateAssetLabels: true},
		},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			got := permissions(test.message)

			// assert
			assert.Equal(t, test.want, got)
		})
	}
}

func TestNewCreateRoleResponseGivesEachPermissionItsOwnField(t *testing.T) {
	t.Parallel()

	for description, granted := range map[string]model.ProjectPermissions{
		"create roles":        {CreateRoles: true},
		"escalate":            {Escalate: true},
		"create bindings":     {CreateBindings: true},
		"bind":                {Bind: true},
		"create assets":       {CreateAssets: true},
		"update asset labels": {UpdateAssetLabels: true},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			response, err := newCreateRoleResponse(&model.Role{Permissions: granted})

			// assert
			require.NoError(t, err)
			assert.Equal(t, granted, permissions(response.GetPermissions()))
		})
	}
}

func TestAssetRulesTakesTheLabelsToMatchFromEachRule(t *testing.T) {
	t.Parallel()

	// arrange
	messages := []*authorityv1.CreateRoleRequest_AssetRule{
		{LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
		{LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{MatchLabels: map[string]string{"team": "payments", "canary": ""}}},
	}

	// act
	rules, err := assetRules(messages)

	// assert
	require.NoError(t, err)
	assert.Equal(t, []model.AssetRule{
		{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
		{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"team": "payments", "canary": ""}}},
	}, rules)
}

func TestAssetRulesKeepsAnEmptyLabelSelectorAsASelectorWithoutLabels(t *testing.T) {
	t.Parallel()

	// arrange
	messages := []*authorityv1.CreateRoleRequest_AssetRule{{LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{}}}

	// act
	rules, err := assetRules(messages)

	// assert
	require.NoError(t, err)
	require.Len(t, rules, 1)
	require.NotNil(t, rules[0].LabelSelector)
	assert.Empty(t, rules[0].LabelSelector.MatchLabels)
}

func TestAssetRulesRefusesARuleWithoutALabelSelector(t *testing.T) {
	t.Parallel()

	for description, messages := range map[string][]*authorityv1.CreateRoleRequest_AssetRule{
		"the only rule": {{}},
		"after a rule that has one": {
			{LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
			{},
		},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			rules, err := assetRules(messages)

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.Nil(t, rules)
		})
	}
}

func TestAssetRulesRefusesAFieldThatTheAuthorityDoesNotKnow(t *testing.T) {
	t.Parallel()

	// arrange
	unknownField := protowire.AppendVarint(protowire.AppendTag(nil, 99, protowire.VarintType), 1)

	ruleWithUnknownField := &authorityv1.CreateRoleRequest_AssetRule{
		LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{},
	}
	ruleWithUnknownField.ProtoReflect().SetUnknown(unknownField)

	labelSelectorWithUnknownField := &authorityv1.CreateRoleRequest_LabelSelector{}
	labelSelectorWithUnknownField.ProtoReflect().SetUnknown(unknownField)

	for description, message := range map[string]*authorityv1.CreateRoleRequest_AssetRule{
		"in the rule":           ruleWithUnknownField,
		"in the label selector": {LabelSelector: labelSelectorWithUnknownField},
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			rules, err := assetRules([]*authorityv1.CreateRoleRequest_AssetRule{message})

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.Nil(t, rules)
		})
	}
}

func TestCreateRoleRefusesAnAssetRuleWithoutALabelSelectorThatNoInterceptorChecked(t *testing.T) {
	t.Parallel()

	// arrange
	service := NewRoleService(nil)
	request := connect.NewRequest(createRoleRequestWithLabelSelector(nil))

	// act
	_, err := service.CreateRole(signedInContext(t), request)

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestCreateRoleRefusesACallWithoutASession(t *testing.T) {
	t.Parallel()

	// arrange
	service := NewRoleService(nil)
	request := connect.NewRequest(&authorityv1.CreateRoleRequest{ProjectName: "payments", Name: "operator"})

	// act
	_, err := service.CreateRole(t.Context(), request)

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestNewCreateRoleResponseHoldsTheLabelsToMatchOfEachAssetRule(t *testing.T) {
	t.Parallel()

	// arrange
	role := &model.Role{AssetRules: []model.AssetRule{
		{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
		{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"team": "payments", "canary": ""}}},
	}}

	// act
	response, err := newCreateRoleResponse(role)

	// assert
	require.NoError(t, err)
	require.Len(t, response.GetAssetRules(), 2)
	assert.Equal(t, map[string]string{"env": "prod"}, response.GetAssetRules()[0].GetLabelSelector().GetMatchLabels())
	assert.Equal(t, map[string]string{"team": "payments", "canary": ""}, response.GetAssetRules()[1].GetLabelSelector().GetMatchLabels())
}

func TestNewCreateRoleResponseGivesAnAssetRuleWithAnEmptyLabelSelectorItsSelector(t *testing.T) {
	t.Parallel()

	// arrange
	role := &model.Role{AssetRules: []model.AssetRule{{LabelSelector: &model.LabelSelector{}}}}

	// act
	response, err := newCreateRoleResponse(role)

	// assert
	require.NoError(t, err)
	require.Len(t, response.GetAssetRules(), 1)
	assert.NotNil(t, response.GetAssetRules()[0].GetLabelSelector())
}

func TestNewCreateRoleResponseFailsForAnAssetRuleWithoutALabelSelector(t *testing.T) {
	t.Parallel()

	// arrange
	role := &model.Role{AssetRules: []model.AssetRule{{}}}

	// act
	_, err := newCreateRoleResponse(role)

	// assert
	assert.ErrorContains(t, err, "has an asset rule without a label selector")
}

func TestListRolesRequestRefusesAProjectNameOfAnotherForm(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.ListRolesRequest{ProjectName: "Payments"})

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "project_name: must start with a lowercase letter")
}

func TestNewListedRoleHoldsTheRoleWithItsProjectIDNameAndPermissions(t *testing.T) {
	t.Parallel()

	// arrange
	role := &model.Role{
		ID:          model.RoleID{1},
		ProjectID:   model.ProjectID{2},
		Name:        "operator",
		Permissions: model.ProjectPermissions{CreateRoles: true, Bind: true},
	}

	// act
	message, err := newListedRole(role)

	// assert
	require.NoError(t, err)
	assert.Equal(t, role.ID.String(), message.GetId())
	assert.Equal(t, role.ProjectID.String(), message.GetProjectId())
	assert.Equal(t, "operator", message.GetName())
	assert.Equal(t, role.Permissions, permissions(message.GetPermissions()))
}

func TestNewListedRoleHoldsTheLabelsToMatchOfEachAssetRule(t *testing.T) {
	t.Parallel()

	// arrange
	role := &model.Role{AssetRules: []model.AssetRule{
		{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}},
		{LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"team": "payments", "canary": ""}}},
	}}

	// act
	message, err := newListedRole(role)

	// assert
	require.NoError(t, err)
	require.Len(t, message.GetAssetRules(), 2)
	assert.Equal(t, map[string]string{"env": "prod"}, message.GetAssetRules()[0].GetLabelSelector().GetMatchLabels())
	assert.Equal(t, map[string]string{"team": "payments", "canary": ""}, message.GetAssetRules()[1].GetLabelSelector().GetMatchLabels())
}

func TestNewListedRoleGivesAnAssetRuleWithAnEmptyLabelSelectorItsSelector(t *testing.T) {
	t.Parallel()

	// arrange
	role := &model.Role{AssetRules: []model.AssetRule{{LabelSelector: &model.LabelSelector{}}}}

	// act
	message, err := newListedRole(role)

	// assert
	require.NoError(t, err)
	require.Len(t, message.GetAssetRules(), 1)
	assert.NotNil(t, message.GetAssetRules()[0].GetLabelSelector())
}

func TestNewListedRoleFailsForAnAssetRuleWithoutALabelSelector(t *testing.T) {
	t.Parallel()

	// arrange
	role := &model.Role{AssetRules: []model.AssetRule{{}}}

	// act
	_, err := newListedRole(role)

	// assert
	assert.ErrorContains(t, err, "has an asset rule without a label selector")
}

// refusedNames holds one name for each way of breaking the rule that project,
// role and asset names share.
func refusedNames() map[string]string {
	return map[string]string{
		"empty":              "",
		"uppercase letter":   "Operator",
		"digit at the start": "1operator",
		"dash at the end":    "operator-",
		"underscore":         "operator_1",
		"space inside":       "operator 1",
		"64 characters":      "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}
}

func createRoleRequestWithLabelSelector(labelSelector *authorityv1.CreateRoleRequest_LabelSelector) *authorityv1.CreateRoleRequest {
	return &authorityv1.CreateRoleRequest{
		ProjectName: "payments",
		Name:        "operator",
		AssetRules:  []*authorityv1.CreateRoleRequest_AssetRule{{LabelSelector: labelSelector}},
	}
}

func createRoleRequestWithAssetRules(count int) *authorityv1.CreateRoleRequest {
	request := &authorityv1.CreateRoleRequest{ProjectName: "payments", Name: "operator"}

	for range count {
		request.AssetRules = append(request.AssetRules, &authorityv1.CreateRoleRequest_AssetRule{
			LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{},
		})
	}

	return request
}

func numberedLabels(count int) map[string]string {
	labels := make(map[string]string, count)

	for i := range count {
		labels[fmt.Sprintf("key%d", i)] = "value"
	}

	return labels
}
