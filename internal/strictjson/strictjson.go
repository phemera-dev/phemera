// Package strictjson makes a connect API refuse a JSON request with a field
// that the request message doesn't have.
package strictjson

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// HandlerOption returns an option that makes a connect handler fail a JSON
// request with invalid_argument if the request has a field that its message
// doesn't have. Binary protobuf requests and all responses stay as connect-go
// handles them by default.
func HandlerOption() connect.HandlerOption {
	// connect-go finds a codec by what follows "application/" or "+" in the content type, charset included.
	return connect.WithHandlerOptions(
		connect.WithCodec(codec{name: "json"}),
		connect.WithCodec(codec{name: "json; charset=utf-8"}),
	)
}

type codec struct {
	name string
}

func (c codec) Name() string {
	return c.name
}

func (c codec) Marshal(message any) ([]byte, error) {
	return c.MarshalAppend(nil, message)
}

// connect-go calls this method instead of Marshal, with a buffer that it reuses.
func (c codec) MarshalAppend(buffer []byte, message any) ([]byte, error) {
	protoMessage, ok := message.(proto.Message)
	if !ok {
		return nil, errNotProto(message)
	}

	return protojson.MarshalOptions{}.MarshalAppend(buffer, protoMessage)
}

// The error texts for an empty body and for JSON that doesn't decode are the ones of connect-go's own JSON codec.
func (c codec) Unmarshal(data []byte, message any) error {
	protoMessage, ok := message.(proto.Message)
	if !ok {
		return errNotProto(message)
	}

	if len(data) == 0 {
		return errors.New("zero-length payload is not a valid JSON object")
	}

	err := protojson.UnmarshalOptions{}.Unmarshal(data, protoMessage)
	if err != nil {
		return fmt.Errorf("unmarshal into %T: %w", message, err)
	}

	return nil
}

func errNotProto(message any) error {
	return fmt.Errorf("%T doesn't implement proto.Message", message)
}
