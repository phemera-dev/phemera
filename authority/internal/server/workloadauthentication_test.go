package server

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestWorkloadAuthenticationWrapUnary(t *testing.T) {
	t.Parallel()

	for _, allowed := range []bool{false, true} {
		name := "denied"
		if allowed {
			name = "development bypass"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			request := connect.NewRequest(&emptypb.Empty{})
			response := connect.NewResponse(&emptypb.Empty{})
			called := false
			interceptor := workloadAuthentication{devAllowUnauthenticated: allowed}
			handler := interceptor.WrapUnary(func(_ context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				called = true

				assert.Same(t, request, req)

				return response, nil
			})

			// act
			got, err := handler(t.Context(), request)

			// assert
			assert.Equal(t, allowed, called)

			if allowed {
				require.NoError(t, err)
				assert.Same(t, response, got)
			} else {
				assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
				assert.Nil(t, got)
			}
		})
	}
}

func TestWorkloadAuthenticationWrapStreamingHandler(t *testing.T) {
	t.Parallel()

	for _, allowed := range []bool{false, true} {
		name := "denied"
		if allowed {
			name = "development bypass"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			called := false
			interceptor := workloadAuthentication{devAllowUnauthenticated: allowed}
			handler := interceptor.WrapStreamingHandler(func(context.Context, connect.StreamingHandlerConn) error {
				called = true

				return nil
			})

			// act
			err := handler(t.Context(), nil)

			// assert

			assert.Equal(t, allowed, called)

			if allowed {
				require.NoError(t, err)
			} else {
				assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
			}
		})
	}
}

func TestWorkloadAuthenticationLeavesStreamingClientsUnchanged(t *testing.T) {
	t.Parallel()

	// arrange
	called := false
	interceptor := workloadAuthentication{}
	client := interceptor.WrapStreamingClient(func(context.Context, connect.Spec) connect.StreamingClientConn {
		called = true

		return nil
	})

	// act
	client(t.Context(), connect.Spec{})

	// assert
	assert.True(t, called)
}
