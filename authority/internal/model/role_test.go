package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLabelSelectorSelectsLabelsThatHoldEachOfItsLabels(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		matchLabels map[string]string
		labels      map[string]string
		selected    bool
	}{
		"the same labels": {
			matchLabels: map[string]string{"env": "prod"},
			labels:      map[string]string{"env": "prod"},
			selected:    true,
		},
		"more labels than the selector names": {
			matchLabels: map[string]string{"env": "prod"},
			labels:      map[string]string{"env": "prod", "team": "payments"},
			selected:    true,
		},
		"a selector without labels": {
			matchLabels: nil,
			labels:      map[string]string{"env": "prod"},
			selected:    true,
		},
		"a selector without labels and no labels": {
			matchLabels: map[string]string{},
			labels:      nil,
			selected:    true,
		},
		"another value for the label": {
			matchLabels: map[string]string{"env": "prod"},
			labels:      map[string]string{"env": "staging"},
			selected:    false,
		},
		"the value in another letter case": {
			matchLabels: map[string]string{"env": "prod"},
			labels:      map[string]string{"env": "Prod"},
			selected:    false,
		},
		"the label is missing": {
			matchLabels: map[string]string{"env": "prod"},
			labels:      map[string]string{"team": "payments"},
			selected:    false,
		},
		"no labels": {
			matchLabels: map[string]string{"env": "prod"},
			labels:      nil,
			selected:    false,
		},
		"only the first of two labels": {
			matchLabels: map[string]string{"env": "prod", "team": "payments"},
			labels:      map[string]string{"env": "prod"},
			selected:    false,
		},
		"only the second of two labels": {
			matchLabels: map[string]string{"env": "prod", "team": "payments"},
			labels:      map[string]string{"team": "payments"},
			selected:    false,
		},
		"an empty value where the label is missing": {
			matchLabels: map[string]string{"env": ""},
			labels:      map[string]string{"team": "payments"},
			selected:    false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			selector := &LabelSelector{MatchLabels: test.matchLabels}

			// act
			selected := selector.Selects(test.labels)

			// assert
			assert.Equal(t, test.selected, selected)
		})
	}
}

func TestLabelSelectorThatIsNilSelectsNothing(t *testing.T) {
	t.Parallel()

	// arrange
	var selector *LabelSelector

	// act
	selected := selector.Selects(map[string]string{"env": "prod"})

	// assert
	assert.False(t, selected)
}

func TestRoleSelectsAnAssetOfItsProjectThatOneOfItsRulesSelects(t *testing.T) {
	t.Parallel()

	projectID, otherProjectID := ProjectID{1}, ProjectID{2}
	prod := AssetRule{LabelSelector: &LabelSelector{MatchLabels: map[string]string{"env": "prod"}}}
	staging := AssetRule{LabelSelector: &LabelSelector{MatchLabels: map[string]string{"env": "staging"}}}
	everyAsset := AssetRule{LabelSelector: &LabelSelector{}}

	for name, test := range map[string]struct {
		role     Role
		selected bool
	}{
		"the only rule selects the asset": {
			role:     Role{ProjectID: projectID, AssetRules: []AssetRule{prod}},
			selected: true,
		},
		"only the second rule selects the asset": {
			role:     Role{ProjectID: projectID, AssetRules: []AssetRule{staging, prod}},
			selected: true,
		},
		"a rule that selects every asset": {
			role:     Role{ProjectID: projectID, AssetRules: []AssetRule{everyAsset}},
			selected: true,
		},
		"no rule selects the asset": {
			role:     Role{ProjectID: projectID, AssetRules: []AssetRule{staging}},
			selected: false,
		},
		"the role has no rules": {
			role:     Role{ProjectID: projectID},
			selected: false,
		},
		"the only rule has no selector": {
			role:     Role{ProjectID: projectID, AssetRules: []AssetRule{{}}},
			selected: false,
		},
		"the role belongs to another project": {
			role:     Role{ProjectID: otherProjectID, AssetRules: []AssetRule{everyAsset}},
			selected: false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			asset := &Asset{ProjectID: projectID, Labels: map[string]string{"env": "prod"}}

			// act
			selected := test.role.SelectsAsset(asset)

			// assert
			assert.Equal(t, test.selected, selected)
		})
	}
}
