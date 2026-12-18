package api

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/service"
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

func TestCreateBindingRefusesACallWithoutALoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewBindingService(nil)
	request := connect.NewRequest(&authorityv1.CreateBindingRequest{ProjectName: "payments", RoleName: "operator", UserName: "alice"})

	// act
	_, err := handler.CreateBinding(t.Context(), request)

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestDeleteBindingRefusesACallWithoutALoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewBindingService(nil)
	request := connect.NewRequest(&authorityv1.DeleteBindingRequest{
		ProjectName: "payments",
		BindingId:   "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13",
	})

	// act
	_, err := handler.DeleteBinding(t.Context(), request)

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestCreateBindingCreatesTheBindingForTheUserOfTheLoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	ctx := signedInContext(t)
	loginSession, err := loginSessionFromContext(ctx)
	require.NoError(t, err)

	bindings := &fakeBindings{created: &model.BindingWithNames{}}
	handler := NewBindingService(bindings)
	request := connect.NewRequest(&authorityv1.CreateBindingRequest{ProjectName: "payments", RoleName: "operator", UserName: "bob"})

	// act
	_, err = handler.CreateBinding(ctx, request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, loginSession.UserID, bindings.signedInUserID)
}

func TestCreateBindingCreatesTheBindingWithTheNamesOfTheRequest(t *testing.T) {
	t.Parallel()

	// arrange
	bindings := &fakeBindings{created: &model.BindingWithNames{}}
	handler := NewBindingService(bindings)
	request := connect.NewRequest(&authorityv1.CreateBindingRequest{ProjectName: "payments", RoleName: "operator", UserName: "bob"})

	// act
	_, err := handler.CreateBinding(signedInContext(t), request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, "payments", bindings.projectName)
	assert.Equal(t, "operator", bindings.roleName)
	assert.Equal(t, "bob", bindings.userName)
}

func TestCreateBindingAnswersPermissionDeniedToAUserWithoutThePermissions(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewBindingService(&fakeBindings{err: service.ErrPermissionDenied})
	request := connect.NewRequest(&authorityv1.CreateBindingRequest{ProjectName: "payments", RoleName: "operator", UserName: "bob"})

	// act
	_, err := handler.CreateBinding(signedInContext(t), request)

	// assert
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func TestDeleteBindingDeletesTheBindingForTheUserOfTheLoginSession(t *testing.T) {
	t.Parallel()

	// arrange
	ctx := signedInContext(t)
	loginSession, err := loginSessionFromContext(ctx)
	require.NoError(t, err)

	bindings := &fakeBindings{}
	handler := NewBindingService(bindings)
	request := connect.NewRequest(&authorityv1.DeleteBindingRequest{
		ProjectName: "payments",
		BindingId:   "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13",
	})

	// act
	_, err = handler.DeleteBinding(ctx, request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, loginSession.UserID, bindings.signedInUserID)
}

func TestDeleteBindingDeletesTheBindingWithTheIDOfTheRequestFromItsProject(t *testing.T) {
	t.Parallel()

	// arrange
	bindings := &fakeBindings{}
	handler := NewBindingService(bindings)
	request := connect.NewRequest(&authorityv1.DeleteBindingRequest{
		ProjectName: "payments",
		BindingId:   "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13",
	})

	// act
	_, err := handler.DeleteBinding(signedInContext(t), request)

	// assert
	require.NoError(t, err)
	assert.Equal(t, "payments", bindings.projectName)
	assert.Equal(t, model.BindingID(uuid.MustParse("5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13")), bindings.bindingID)
}

func TestDeleteBindingAnswersPermissionDeniedToAUserWithoutThePermissions(t *testing.T) {
	t.Parallel()

	// arrange
	handler := NewBindingService(&fakeBindings{err: service.ErrPermissionDenied})
	request := connect.NewRequest(&authorityv1.DeleteBindingRequest{
		ProjectName: "payments",
		BindingId:   "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13",
	})

	// act
	_, err := handler.DeleteBinding(signedInContext(t), request)

	// assert
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

type fakeBindings struct {
	created *model.BindingWithNames
	err     error

	signedInUserID model.UserID
	projectName    string
	roleName       string
	userName       string
	bindingID      model.BindingID
}

func (f *fakeBindings) Create(
	_ context.Context,
	signedInUserID model.UserID,
	projectName string,
	roleName string,
	userName string,
) (*model.BindingWithNames, error) {
	f.signedInUserID = signedInUserID
	f.projectName = projectName
	f.roleName = roleName
	f.userName = userName

	return f.created, f.err
}

func (*fakeBindings) List(context.Context, string) ([]*model.BindingWithNames, error) {
	return nil, nil
}

func (f *fakeBindings) Delete(_ context.Context, signedInUserID model.UserID, projectName string, bindingID model.BindingID) error {
	f.signedInUserID = signedInUserID
	f.projectName = projectName
	f.bindingID = bindingID

	return f.err
}
