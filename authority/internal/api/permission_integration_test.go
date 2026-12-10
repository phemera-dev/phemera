//go:build integration

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/validate"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/model"
	"github.com/phemera-dev/phemera/authority/internal/secretengine/postgres"
	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/secretengine"
)

var _ = Describe("The permissions of the signed-in user", func() {
	var (
		data       *store.Store
		payments   *model.Project
		alice      model.UserID
		aliceToken secret.String
		roles      authorityv1connect.RoleServiceClient
		bindings   authorityv1connect.BindingServiceClient
		assets     authorityv1connect.AssetServiceClient
	)

	BeforeEach(func(ctx SpecContext) {
		var err error

		pool, newData := storetest.New(ctx)
		data = newData

		Expect(postgres.CreateSchema(ctx, pool)).To(Succeed())

		engines := secretengine.NewEngines(map[string]secretengine.Engine{"test-engine": postgres.New(pool)})
		authorizer := service.NewAuthorizer(data.Projects(), data.Roles())
		sessions := newSessions(data)
		options := connect.WithInterceptors(NewSessionInterceptor(sessions), validate.NewInterceptor())

		mux := http.NewServeMux()
		mux.Handle(authorityv1connect.NewRoleServiceHandler(
			NewRoleService(service.NewRoles(authorizer, data.Projects(), data.Roles(), data)), options))
		mux.Handle(authorityv1connect.NewBindingServiceHandler(
			NewBindingService(service.NewBindings(authorizer, data.Projects(), data.Roles(), data.Users(), data.Bindings(), data)),
			options))
		mux.Handle(authorityv1connect.NewAssetServiceHandler(
			NewAssetService(service.NewAssets(authorizer, data.Projects(), data.Assets(), data, engines, "test-engine")), options))

		server := httptest.NewServer(mux)
		DeferCleanup(server.Close)

		roles = authorityv1connect.NewRoleServiceClient(server.Client(), server.URL)
		bindings = authorityv1connect.NewBindingServiceClient(server.Client(), server.URL)
		assets = authorityv1connect.NewAssetServiceClient(server.Client(), server.URL)

		payments, err = service.NewProjects(data.Projects(), data).Create(ctx, storetest.AddUser(ctx, data, "carol"), "payments")
		Expect(err).NotTo(HaveOccurred())

		alice = storetest.AddUser(ctx, data, "alice")
		aliceToken, err = sessions.Issue(ctx, alice)
		Expect(err).NotTo(HaveOccurred())
	})

	createRole := func(ctx context.Context, message *authorityv1.CreateRoleRequest) (*authorityv1.CreateRoleResponse, error) {
		response, err := roles.CreateRole(ctx, withToken(message, aliceToken))
		if err != nil {
			return nil, err
		}

		return response.Msg, nil
	}

	createBinding := func(ctx context.Context, roleName string, userName string) (*authorityv1.CreateBindingResponse, error) {
		response, err := bindings.CreateBinding(ctx, withToken(&authorityv1.CreateBindingRequest{
			ProjectName: "payments",
			RoleName:    roleName,
			UserName:    userName,
		}, aliceToken))
		if err != nil {
			return nil, err
		}

		return response.Msg, nil
	}

	deleteBinding := func(ctx context.Context, projectName string, bindingID string) error {
		_, err := bindings.DeleteBinding(ctx, withToken(&authorityv1.DeleteBindingRequest{
			ProjectName: projectName,
			BindingId:   bindingID,
		}, aliceToken))

		return err
	}

	createAsset := func(ctx context.Context, labels map[string]string) (*authorityv1.CreateAssetResponse, error) {
		message := validCreateAssetRequest()
		message.Labels = labels
		message.GetSsh().GetTarget().HostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

		response, err := assets.CreateAsset(ctx, withToken(message, aliceToken))
		if err != nil {
			return nil, err
		}

		return response.Msg, nil
	}

	Describe("CreateRole", func() {
		It("answers permission_denied to a user without a role in the project", func(ctx SpecContext) {
			_, err := createRole(ctx, &authorityv1.CreateRoleRequest{ProjectName: "payments", Name: "operator"})

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
			Expect(err).To(MatchError(ContainSubstring("permission denied")))
		}, SpecTimeout(30*time.Second))

		It("answers permission_denied for a project that doesn't exist", func(ctx SpecContext) {
			_, err := createRole(ctx, &authorityv1.CreateRoleRequest{ProjectName: "billing", Name: "operator"})

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("creates a role with every permission for a user who may create roles and escalate", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "role-admin", model.ProjectPermissions{CreateRoles: true, Escalate: true})

			everyPermission := &authorityv1.ProjectPermissions{
				CreateRoles:       true,
				Escalate:          true,
				CreateBindings:    true,
				Bind:              true,
				CreateAssets:      true,
				UpdateAssetLabels: true,
			}

			role, err := createRole(ctx, &authorityv1.CreateRoleRequest{
				ProjectName: "payments",
				Name:        "owner",
				Permissions: everyPermission,
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(permissions(role.GetPermissions())).To(Equal(permissions(everyPermission)))

			stored, err := data.Roles().FindByProjectIDAndName(ctx, payments.ID, "owner")

			Expect(err).NotTo(HaveOccurred())
			Expect(stored.Permissions).To(Equal(permissions(everyPermission)))
		}, SpecTimeout(30*time.Second))
	})

	Describe("CreateBinding", func() {
		It("answers permission_denied to a user who gives themselves a role without holding one", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, storetest.AddUser(ctx, data, "bob"), "owner", model.ProjectPermissions{
				CreateBindings: true,
				Bind:           true,
			})

			_, err := createBinding(ctx, "owner", "alice")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
			Expect(data.Roles().ListForProjectIDAndUserID(ctx, payments.ID, alice)).To(BeEmpty())
		}, SpecTimeout(30*time.Second))

		It("answers permission_denied when only the user who gets the role may create bindings", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, storetest.AddUser(ctx, data, "bob"), "owner", model.ProjectPermissions{
				CreateBindings: true,
				Bind:           true,
			})

			_, err := createBinding(ctx, "owner", "bob")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("answers permission_denied, not not_found, for a role and a user that don't exist", func(ctx SpecContext) {
			_, err := createBinding(ctx, "auditor", "dave")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("creates the binding for a user who may create bindings and bind", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "binder", model.ProjectPermissions{CreateBindings: true, Bind: true})
			storetest.AddUser(ctx, data, "bob")

			binding, err := createBinding(ctx, "binder", "bob")

			Expect(err).NotTo(HaveOccurred())
			Expect(binding.GetRoleName()).To(Equal("binder"))
			Expect(binding.GetUserName()).To(Equal("bob"))
		}, SpecTimeout(30*time.Second))

		It("answers not_found to a user who may create bindings and bind, for a user that doesn't exist", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "binder", model.ProjectPermissions{CreateBindings: true, Bind: true})

			_, err := createBinding(ctx, "binder", "dave")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeNotFound))
		}, SpecTimeout(30*time.Second))
	})

	Describe("DeleteBinding", func() {
		var administratorBindingID string

		BeforeEach(func(ctx SpecContext) {
			listed, err := data.Bindings().ListForProjectID(ctx, payments.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(listed).To(HaveExactElements(HaveField("RoleName", "project-administrator")))

			administratorBindingID = listed[0].ID.String()
		})

		It("answers permission_denied to a user without a role in the project and keeps the binding", func(ctx SpecContext) {
			err := deleteBinding(ctx, "payments", administratorBindingID)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
			Expect(data.Bindings().ListForProjectID(ctx, payments.ID)).To(HaveLen(1))
		}, SpecTimeout(30*time.Second))

		It("answers permission_denied to a user who may only create bindings and keeps the binding", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "binding-author", model.ProjectPermissions{CreateBindings: true})

			err := deleteBinding(ctx, "payments", administratorBindingID)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
			Expect(data.Bindings().ListForProjectID(ctx, payments.ID)).To(HaveLen(2))
		}, SpecTimeout(30*time.Second))

		It("answers permission_denied, not not_found, for a binding ID that no binding has", func(ctx SpecContext) {
			err := deleteBinding(ctx, "payments", "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("answers permission_denied for a project that doesn't exist", func(ctx SpecContext) {
			err := deleteBinding(ctx, "billing", administratorBindingID)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		}, SpecTimeout(30*time.Second))

		It("deletes the binding for a user who may create bindings and bind", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "binder", model.ProjectPermissions{CreateBindings: true, Bind: true})

			err := deleteBinding(ctx, "payments", administratorBindingID)

			Expect(err).NotTo(HaveOccurred())
			Expect(data.Bindings().ListForProjectID(ctx, payments.ID)).To(HaveExactElements(HaveField("RoleName", "binder")))
		}, SpecTimeout(30*time.Second))

		It("answers not_found to a user who may create bindings and bind, for a binding ID that no binding has", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "binder", model.ProjectPermissions{CreateBindings: true, Bind: true})

			err := deleteBinding(ctx, "payments", "5b0e7c1a-3f52-4d0c-9a41-6f2d8c7e9b13")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeNotFound))
		}, SpecTimeout(30*time.Second))
	})

	Describe("CreateAsset", func() {
		It("answers permission_denied to a user without a role in the project and stores no asset", func(ctx SpecContext) {
			_, err := createAsset(ctx, nil)

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
			Expect(data.Assets().ListForProjectID(ctx, payments.ID)).To(BeEmpty())
		}, SpecTimeout(30*time.Second))

		It("creates the asset for a user who may create assets", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "asset-author", model.ProjectPermissions{CreateAssets: true})

			asset, err := createAsset(ctx, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(asset.GetProjectId()).To(Equal(payments.ID.String()))
		}, SpecTimeout(30*time.Second))

		It("answers permission_denied for an asset with labels to a user who may only create assets", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "asset-author", model.ProjectPermissions{CreateAssets: true})

			_, err := createAsset(ctx, map[string]string{"env": "prod"})

			Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
			Expect(data.Assets().ListForProjectID(ctx, payments.ID)).To(BeEmpty())
		}, SpecTimeout(30*time.Second))

		It("creates an asset with labels for a user who may create assets and change labels", func(ctx SpecContext) {
			storetest.AddBoundRole(ctx, data, payments.ID, alice, "asset-author", model.ProjectPermissions{
				CreateAssets:      true,
				UpdateAssetLabels: true,
			})

			asset, err := createAsset(ctx, map[string]string{"env": "prod"})

			Expect(err).NotTo(HaveOccurred())
			Expect(asset.GetLabels()).To(Equal(map[string]string{"env": "prod"}))
		}, SpecTimeout(30*time.Second))
	})
})

func withToken[Message any](message *Message, token secret.String) *connect.Request[Message] {
	request := connect.NewRequest(message)
	request.Header().Set("Authorization", "Bearer "+token.Reveal())

	return request
}
