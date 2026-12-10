package server

import (
	"context"
	"errors"

	"connectrpc.com/connect"
)

// workloadAuthentication denies calls until #190, unless the development
// bypass is enabled. The bypass does not authenticate callers.
type workloadAuthentication struct {
	devAllowUnauthenticated bool
}

func (i workloadAuthentication) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if err := i.authenticate(); err != nil {
			return nil, err
		}

		return next(ctx, req)
	}
}

func (workloadAuthentication) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (i workloadAuthentication) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		if err := i.authenticate(); err != nil {
			return err
		}

		return next(ctx, conn)
	}
}

func (i workloadAuthentication) authenticate() error {
	if i.devAllowUnauthenticated {
		return nil
	}

	return connect.NewError(connect.CodeUnauthenticated, errors.New("workload authentication is required"))
}
