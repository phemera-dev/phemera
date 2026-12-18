package authority

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPClientDoesNotFollowARedirect(t *testing.T) {
	t.Parallel()

	// arrange
	var followed atomic.Bool

	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		followed.Store(true)
	}))
	t.Cleanup(destination.Close)

	redirecting := httptest.NewServer(http.RedirectHandler(destination.URL, http.StatusTemporaryRedirect))
	t.Cleanup(redirecting.Close)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, redirecting.URL, strings.NewReader("the-ticket"))
	require.NoError(t, err)

	// act
	response, err := newHTTPClient().Do(request)

	// assert
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	assert.Equal(t, http.StatusTemporaryRedirect, response.StatusCode)
	assert.False(t, followed.Load())
}
