package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/The127/go-clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/phemera-dev/phemera/authority/internal/model"
	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/logging"
	"github.com/phemera-dev/phemera/internal/secret"
)

func TestRequestLogShowsTheCodeTheClientGets(t *testing.T) {
	t.Parallel()

	// arrange
	var out bytes.Buffer

	const procedure = "/phemera.test.v1.TestService/Fail"

	mux := http.NewServeMux()
	mux.Handle(procedure, connect.NewUnaryHandler(procedure,
		func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
			return nil, errors.New("reading the text: connection refused")
		},
		connect.WithInterceptors(interceptors(clock.NewSystemClock(), anySession{})...)))

	server := httptest.NewUnstartedServer(mux)
	server.Config.BaseContext = func(net.Listener) context.Context {
		return logging.NewContext(context.Background(), logging.New(&out, slog.LevelInfo, logging.FormatText))
	}
	server.Start()

	closeServerOnce := sync.OnceFunc(server.Close)
	t.Cleanup(closeServerOnce)

	client := connect.NewClient[emptypb.Empty, emptypb.Empty](server.Client(), server.URL+procedure)
	request := connect.NewRequest(&emptypb.Empty{})
	request.Header().Set("Authorization", "Bearer abc")

	// act
	_, err := client.CallUnary(t.Context(), request)

	closeServerOnce()

	// assert
	require.Error(t, err)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	assert.Contains(t, out.String(), "code=internal")
}

func TestInterceptorsRefuseACallWithoutASessionToken(t *testing.T) {
	t.Parallel()

	// arrange
	client := clientOfSucceedingHandler(t, "/phemera.test.v1.TestService/Succeed")

	// act
	_, err := client.CallUnary(t.Context(), connect.NewRequest(&emptypb.Empty{}))

	// assert
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestInterceptorsLetLoginThroughWithoutASessionToken(t *testing.T) {
	t.Parallel()

	// arrange
	client := clientOfSucceedingHandler(t, authorityv1connect.LoginServiceLoginProcedure)

	// act
	_, err := client.CallUnary(t.Context(), connect.NewRequest(&emptypb.Empty{}))

	// assert
	assert.NoError(t, err)
}

func TestExternalAPIRefusesAJSONRequestWithAnUnknownField(t *testing.T) {
	t.Parallel()

	// arrange
	handler := externalAPIServer("", nil, clock.NewSystemClock(), nil, nil, nil, nil, nil, nil, anySession{}).Handler

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	procedures := externalAuthorityProcedures()
	require.NotEmpty(t, procedures)

	for _, procedure := range procedures {
		t.Run(procedure, func(t *testing.T) {
			t.Parallel()

			// act
			answer := postJSON(t, server, procedure, `{"noSuchField": 1}`)

			// assert
			assert.Equal(t, "invalid_argument", answer.Code)
			assert.Contains(t, answer.Message, "noSuchField")
		})
	}
}

func externalAuthorityProcedures() []string {
	var procedures []string

	apiPackage := authorityv1.File_phemera_authority_v1_login_proto.Package()

	protoregistry.GlobalFiles.RangeFilesByPackage(apiPackage, func(file protoreflect.FileDescriptor) bool {
		services := file.Services()
		for i := range services.Len() {
			service := services.Get(i)
			if service.FullName() == authorityv1connect.GatewaySessionServiceName {
				continue // Only the internal listener serves this service.
			}

			methods := service.Methods()
			for j := range methods.Len() {
				procedures = append(procedures, "/"+string(service.FullName())+"/"+string(methods.Get(j).Name()))
			}
		}

		return true
	})

	return procedures
}

// connectError is the body of a failed unary call in the Connect protocol.
type connectError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func postJSON(t *testing.T, server *httptest.Server, procedure, body string) connectError {
	t.Helper()

	response, err := server.Client().Post(server.URL+procedure, "application/json", strings.NewReader(body))
	require.NoError(t, err)

	defer func() { require.NoError(t, response.Body.Close()) }()

	var answer connectError
	require.NoError(t, json.NewDecoder(response.Body).Decode(&answer))

	return answer
}

func clientOfSucceedingHandler(t *testing.T, procedure string) *connect.Client[emptypb.Empty, emptypb.Empty] {
	t.Helper()

	mux := http.NewServeMux()
	mux.Handle(procedure, connect.NewUnaryHandler(procedure,
		func(context.Context, *connect.Request[emptypb.Empty]) (*connect.Response[emptypb.Empty], error) {
			return connect.NewResponse(&emptypb.Empty{}), nil
		},
		connect.WithInterceptors(interceptors(clock.NewSystemClock(), anySession{})...)))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return connect.NewClient[emptypb.Empty, emptypb.Empty](server.Client(), server.URL+procedure)
}

type anySession struct{}

func (anySession) FindByToken(context.Context, secret.String) (model.Session, error) {
	return model.Session{}, nil
}
