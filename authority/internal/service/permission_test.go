package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

func TestEachPermissionReadsItsOwnField(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		holds permission
		only  model.ProjectPermissions
	}{
		"canCreateRoles":       {canCreateRoles, model.ProjectPermissions{CreateRoles: true}},
		"canEscalate":          {canEscalate, model.ProjectPermissions{Escalate: true}},
		"canCreateBindings":    {canCreateBindings, model.ProjectPermissions{CreateBindings: true}},
		"canBind":              {canBind, model.ProjectPermissions{Bind: true}},
		"canCreateAssets":      {canCreateAssets, model.ProjectPermissions{CreateAssets: true}},
		"canUpdateAssetLabels": {canUpdateAssetLabels, model.ProjectPermissions{UpdateAssetLabels: true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			everythingElse := model.ProjectPermissions{
				CreateRoles:       !test.only.CreateRoles,
				Escalate:          !test.only.Escalate,
				CreateBindings:    !test.only.CreateBindings,
				Bind:              !test.only.Bind,
				CreateAssets:      !test.only.CreateAssets,
				UpdateAssetLabels: !test.only.UpdateAssetLabels,
			}

			// act
			heldAlone, heldByTheRest := test.holds(test.only), test.holds(everythingElse)

			// assert
			assert.True(t, heldAlone)
			assert.False(t, heldByTheRest)
		})
	}
}
