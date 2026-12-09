//go:build integration

package api

import (
	"net/http/httptest"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/validate"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/authority/internal/store"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
)

var _ = Describe("ProjectService", func() {
	var (
		data     *store.Store
		sessions *service.Sessions
		client   authorityv1connect.ProjectServiceClient
	)

	BeforeEach(func(ctx SpecContext) {
		_, data = storetest.New(ctx)
		sessions = newSessions(data)

		_, handler := authorityv1connect.NewProjectServiceHandler(
			NewProjectService(service.NewProjects(data.Projects(), data)),
			connect.WithInterceptors(NewSessionInterceptor(sessions), validate.NewInterceptor()),
		)
		server := httptest.NewServer(handler)
		DeferCleanup(server.Close)
		client = authorityv1connect.NewProjectServiceClient(server.Client(), server.URL)
	})

	It("gives the role project-administrator of a new project to the user of the session", func(ctx SpecContext) {
		storetest.AddUser(ctx, data, "alice")

		token, err := sessions.Issue(ctx, storetest.AddUser(ctx, data, "bob"))
		Expect(err).NotTo(HaveOccurred())

		request := connect.NewRequest(&authorityv1.CreateProjectRequest{Name: "payments"})
		request.Header().Set("Authorization", "Bearer "+token.Reveal())

		_, err = client.CreateProject(ctx, request)
		Expect(err).NotTo(HaveOccurred())

		project, err := data.Projects().FindByName(ctx, "payments")
		Expect(err).NotTo(HaveOccurred())

		Expect(data.Bindings().ListForProjectID(ctx, project.ID)).To(HaveExactElements(
			And(HaveField("RoleName", "project-administrator"), HaveField("UserName", "bob")),
		))
	}, SpecTimeout(30*time.Second))
})
