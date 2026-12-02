package strictjson_test

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/typepb"

	"github.com/phemera-dev/phemera/internal/strictjson"
)

func TestHandlerOptionRefusesARequestWithAnUnknownField(t *testing.T) {
	t.Parallel()

	for _, contentType := range []string{"application/json", "application/json; charset=utf-8"} {
		t.Run(contentType, func(t *testing.T) {
			t.Parallel()

			// arrange
			server := serveEcho(t, strictjson.HandlerOption())

			// act
			answer := post(t, server, contentType, `{"name": "host", "nmber": 3}`)

			// assert
			assert.Contains(t, answer, `"code":"invalid_argument"`)
			assert.Contains(t, answer, "nmber")
		})
	}
}

func TestHandlerOptionChangesNoAnswerToARequestWithoutUnknownFields(t *testing.T) {
	t.Parallel()

	for description, body := range map[string]string{
		"known fields": `{"name": "host", "number": 3, "kind": "TYPE_STRING"}`,
		"empty body":   ``,
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// arrange
			defaultServer := serveEcho(t)
			strictServer := serveEcho(t, strictjson.HandlerOption())

			// act
			defaultAnswer := post(t, defaultServer, "application/json", body)
			strictAnswer := post(t, strictServer, "application/json", body)

			// assert
			assert.Equal(t, defaultAnswer, strictAnswer)
		})
	}
}

func serveEcho(t *testing.T, options ...connect.HandlerOption) *httptest.Server {
	t.Helper()

	handler := connect.NewUnaryHandler("/phemera.test.v1.TestService/Echo",
		func(_ context.Context, request *connect.Request[typepb.Field]) (*connect.Response[typepb.Field], error) {
			return connect.NewResponse(request.Msg), nil
		},
		options...)

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server
}

func post(t *testing.T, server *httptest.Server, contentType, body string) string {
	t.Helper()

	response, err := server.Client().Post(server.URL, contentType, strings.NewReader(body))
	require.NoError(t, err)

	defer func() { require.NoError(t, response.Body.Close()) }()

	answer, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	return string(answer)
}
