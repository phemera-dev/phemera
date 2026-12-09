package api

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"

	"github.com/phemera-dev/phemera/authority/internal/model"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

func TestCreateBindingRequestAcceptsTheNamesOfAProjectARoleAndAUser(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.CreateBindingRequest{ProjectName: "team-1", RoleName: "operator-2", UserName: "Alice Example"})

	// assert
	assert.NoError(t, err)
}

func TestCreateBindingRequestRefusesAProjectNameOfAnotherForm(t *testing.T) {
	t.Parallel()

	for description, projectName := range refusedNames() {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := validationError(t, &authorityv1.CreateBindingRequest{ProjectName: projectName, RoleName: "operator", UserName: "alice"})

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.ErrorContains(t, err, "project_name: must start with a lowercase letter")
		})
	}
}

func TestCreateBindingRequestRefusesARoleNameOfAnotherForm(t *testing.T) {
	t.Parallel()

	for description, roleName := range refusedNames() {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := validationError(t, &authorityv1.CreateBindingRequest{ProjectName: "payments", RoleName: roleName, UserName: "alice"})

			// assert
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.ErrorContains(t, err, "role_name: must start with a lowercase letter")
		})
	}
}

func TestCreateBindingRequestRefusesAnEmptyUserName(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.CreateBindingRequest{ProjectName: "payments", RoleName: "operator"})

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "user")
}

func TestListBindingsRequestRefusesAProjectNameOfAnotherForm(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.ListBindingsRequest{ProjectName: "Payments"})

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "project_name: must start with a lowercase letter")
}

func TestNewCreateBindingResponseHoldsTheBindingWithTheNamesOfItsRoleAndUser(t *testing.T) {
	t.Parallel()

	// arrange
	binding := &model.BindingWithNames{
		ID:        model.BindingID{1},
		ProjectID: model.ProjectID{2},
		RoleName:  "operator",
		UserName:  "alice",
	}

	// act
	response := newCreateBindingResponse(binding)

	// assert
	assert.Equal(t, binding.ID.String(), response.GetId())
	assert.Equal(t, binding.ProjectID.String(), response.GetProjectId())
	assert.Equal(t, "operator", response.GetRoleName())
	assert.Equal(t, "alice", response.GetUserName())
}

func TestNewListedBindingHoldsTheBindingWithTheNamesOfItsRoleAndUser(t *testing.T) {
	t.Parallel()

	// arrange
	binding := &model.BindingWithNames{
		ID:        model.BindingID{1},
		ProjectID: model.ProjectID{2},
		RoleName:  "operator",
		UserName:  "alice",
	}

	// act
	message := newListedBinding(binding)

	// assert
	assert.Equal(t, binding.ID.String(), message.GetId())
	assert.Equal(t, binding.ProjectID.String(), message.GetProjectId())
	assert.Equal(t, "operator", message.GetRoleName())
	assert.Equal(t, "alice", message.GetUserName())
}

func TestDeleteBindingRequestRefusesAProjectNameOfAnotherForm(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.DeleteBindingRequest{ProjectName: "Payments", BindingId: "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13"})

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "project_name: must start with a lowercase letter")
}

func TestDeleteBindingRequestRefusesABindingIDThatIsNoUUID(t *testing.T) {
	t.Parallel()

	// act
	err := validationError(t, &authorityv1.DeleteBindingRequest{ProjectName: "payments", BindingId: "not a UUID"})

	// assert
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorContains(t, err, "binding_id")
}

func TestCreateBindingRefusesACallWithoutASession(t *testing.T) {
	t.Parallel()

	// arrange
	service := NewBindingService(nil)
	request := connect.NewRequest(&authorityv1.CreateBindingRequest{ProjectName: "payments", RoleName: "operator", UserName: "alice"})

	// act
	_, err := service.CreateBinding(t.Context(), request)

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestDeleteBindingRefusesACallWithoutASession(t *testing.T) {
	t.Parallel()

	// arrange
	service := NewBindingService(nil)
	request := connect.NewRequest(&authorityv1.DeleteBindingRequest{
		ProjectName: "payments",
		BindingId:   "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13",
	})

	// act
	_, err := service.DeleteBinding(t.Context(), request)

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}
