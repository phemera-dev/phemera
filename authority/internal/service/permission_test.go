package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/phemera-dev/phemera/authority/internal/model"
)

func TestEachPermissionReadsItsOwnField(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		permission         permission
		onlyThisPermission model.ProjectPermissions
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
			everyOtherPermission := model.ProjectPermissions{
				CreateRoles:       !test.onlyThisPermission.CreateRoles,
				Escalate:          !test.onlyThisPermission.Escalate,
				CreateBindings:    !test.onlyThisPermission.CreateBindings,
				Bind:              !test.onlyThisPermission.Bind,
				CreateAssets:      !test.onlyThisPermission.CreateAssets,
				UpdateAssetLabels: !test.onlyThisPermission.UpdateAssetLabels,
			}

			// act
			heldAlone, heldByTheRest := test.permission(test.onlyThisPermission), test.permission(everyOtherPermission)

			// assert
			assert.True(t, heldAlone)
			assert.False(t, heldByTheRest)
		})
	}
}
