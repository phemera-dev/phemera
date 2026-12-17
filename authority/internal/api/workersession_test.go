package api

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authorityinternalv1 "github.com/phemera-dev/phemera/gen/phemera/authorityinternal/v1"
)

func TestIssueSessionCredentialRejectsAnInvalidTicketID(t *testing.T) {
	t.Parallel()

	// arrange
	api := NewWorkerSessionService(nil)
	request := connect.NewRequest(&authorityinternalv1.IssueSessionCredentialRequest{Ticket: "invalid"})

	// act
	response, err := api.IssueSessionCredential(t.Context(), request)

	// assert
	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Nil(t, response)
}
