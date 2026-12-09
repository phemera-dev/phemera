//go:build integration

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/validate"
	"github.com/jackc/pgx/v5/pgxpool"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"

	"github.com/phemera-dev/phemera/authority/internal/service"
	"github.com/phemera-dev/phemera/authority/internal/storetest"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
)

const (
	contentTypeJSON   = "application/json"
	contentTypeBinary = "application/proto"
)

var _ = Describe("RoleService", func() {
	var (
		pool       *pgxpool.Pool
		server     *httptest.Server
		aliceToken secret.String
	)

	BeforeEach(func(ctx SpecContext) {
		dbPool, data := storetest.New(ctx)
		pool = dbPool

		alice := storetest.AddUser(ctx, data, "alice")
		_, err := service.NewProjects(data.Projects(), data).Create(ctx, alice, "payments")
		Expect(err).NotTo(HaveOccurred())

		sessions := newSessions(data)
		aliceToken, err = sessions.Issue(ctx, alice)
		Expect(err).NotTo(HaveOccurred())

		roles := service.NewRoles(service.NewAuthorizer(data.Projects(), data.Roles()), data.Projects(), data.Roles(), data)
		_, handler := authorityv1connect.NewRoleServiceHandler(NewRoleService(roles),
			connect.WithInterceptors(NewSessionInterceptor(sessions), validate.NewInterceptor()))
		server = httptest.NewServer(handler)
		DeferCleanup(server.Close)
	})

	createRole := func(ctx context.Context, contentType string, body []byte) (int, []byte) {
		GinkgoHelper()

		url := server.URL + authorityv1connect.RoleServiceCreateRoleProcedure
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		Expect(err).NotTo(HaveOccurred())
		request.Header.Set("Content-Type", contentType)
		request.Header.Set("Authorization", "Bearer "+aliceToken.Reveal())

		response, err := server.Client().Do(request)
		Expect(err).NotTo(HaveOccurred())

		responseBody, err := io.ReadAll(response.Body)
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Body.Close()).To(Succeed())

		return response.StatusCode, responseBody
	}

	storedAssetRules := func(ctx context.Context) string {
		GinkgoHelper()

		var assetRules string

		Expect(pool.QueryRow(ctx, "SELECT asset_rules FROM roles WHERE name = 'operator'").Scan(&assetRules)).To(Succeed())

		return assetRules
	}

	countOperatorRoles := func(ctx context.Context) int {
		GinkgoHelper()

		var roles int

		Expect(pool.QueryRow(ctx, "SELECT count(*) FROM roles WHERE name = 'operator'").Scan(&roles)).To(Succeed())

		return roles
	}

	DescribeTable("stores an asset rule with an empty label selector as a rule with no labels to match",
		func(ctx SpecContext, contentType string, body []byte) {
			status, _ := createRole(ctx, contentType, body)

			Expect(status).To(Equal(http.StatusOK))
			Expect(storedAssetRules(ctx)).To(MatchJSON(`[{"label_selector": {"match_labels": {}}}]`))
		},
		Entry("from JSON", contentTypeJSON, jsonCreateRoleRequest(`[{"labelSelector": {}}]`)),
		Entry("from binary protobuf", contentTypeBinary, binaryCreateRoleRequest(
			&authorityv1.CreateRoleRequest_AssetRule{LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{}})),
	)

	DescribeTable("stores an asset rule with the labels that its label selector matches",
		func(ctx SpecContext, contentType string, body []byte) {
			status, _ := createRole(ctx, contentType, body)

			Expect(status).To(Equal(http.StatusOK))
			Expect(storedAssetRules(ctx)).To(MatchJSON(`[{"label_selector": {"match_labels": {"env": "prod"}}}]`))
		},
		Entry("from JSON", contentTypeJSON, jsonCreateRoleRequest(`[{"labelSelector": {"matchLabels": {"env": "prod"}}}]`)),
		Entry("from binary protobuf", contentTypeBinary, binaryCreateRoleRequest(&authorityv1.CreateRoleRequest_AssetRule{
			LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{MatchLabels: map[string]string{"env": "prod"}},
		})),
	)

	DescribeTable("refuses an asset rule without a label selector with invalid_argument and stores no role",
		func(ctx SpecContext, contentType string, body []byte) {
			status, responseBody := createRole(ctx, contentType, body)

			Expect(status).To(Equal(http.StatusBadRequest))
			Expect(errorCode(responseBody)).To(Equal("invalid_argument"))
			Expect(countOperatorRoles(ctx)).To(Equal(0))
		},
		Entry("from JSON", contentTypeJSON, jsonCreateRoleRequest(`[{}]`)),
		Entry("from binary protobuf", contentTypeBinary, binaryCreateRoleRequest(&authorityv1.CreateRoleRequest_AssetRule{})),
	)

	It("returns an asset rule with an empty label selector in JSON as a rule with its label selector", func(ctx SpecContext) {
		_, responseBody := createRole(ctx, contentTypeJSON, jsonCreateRoleRequest(`[{"labelSelector": {}}]`))

		var response struct {
			AssetRules json.RawMessage `json:"assetRules"`
		}

		Expect(json.Unmarshal(responseBody, &response)).To(Succeed())
		Expect(response.AssetRules).To(MatchJSON(`[{"labelSelector": {}}]`))
	}, SpecTimeout(30*time.Second))

	It("returns an asset rule with an empty label selector in binary protobuf as a rule with its label selector", func(ctx SpecContext) {
		_, responseBody := createRole(ctx, contentTypeBinary, binaryCreateRoleRequest(
			&authorityv1.CreateRoleRequest_AssetRule{LabelSelector: &authorityv1.CreateRoleRequest_LabelSelector{}}))

		var response authorityv1.CreateRoleResponse

		Expect(proto.Unmarshal(responseBody, &response)).To(Succeed())
		Expect(response.GetAssetRules()).To(HaveLen(1))
		Expect(response.GetAssetRules()[0].GetLabelSelector()).NotTo(BeNil())
	}, SpecTimeout(30*time.Second))
})

func jsonCreateRoleRequest(assetRules string) []byte {
	return []byte(`{"projectName": "payments", "name": "operator", "assetRules": ` + assetRules + `}`)
}

func binaryCreateRoleRequest(assetRule *authorityv1.CreateRoleRequest_AssetRule) []byte {
	GinkgoHelper()

	body, err := proto.Marshal(&authorityv1.CreateRoleRequest{
		ProjectName: "payments",
		Name:        "operator",
		AssetRules:  []*authorityv1.CreateRoleRequest_AssetRule{assetRule},
	})
	Expect(err).NotTo(HaveOccurred())

	return body
}

// The Connect protocol answers a failed call with JSON, whatever the request's encoding was.
func errorCode(responseBody []byte) string {
	GinkgoHelper()

	var failure struct {
		Code string `json:"code"`
	}

	Expect(json.Unmarshal(responseBody, &failure)).To(Succeed())

	return failure.Code
}
