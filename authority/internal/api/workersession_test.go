package api

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
)

func TestIssueSessionCredentialRejectsAnInvalidSessionID(t *testing.T) {
	t.Parallel()

	// arrange
	api := NewWorkerSessionService(nil)
	request := connect.NewRequest(&authorityv1.IssueSessionCredentialRequest{SessionId: "invalid"})

	// act
	response, err := api.IssueSessionCredential(t.Context(), request)

	// assert
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Nil(t, response)
}
