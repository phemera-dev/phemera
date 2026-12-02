package authority_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/ssh-proxy/internal/authority"
)

func TestHTTPClientReachesAServerWhoseCertificateTheCASigned(t *testing.T) {
	t.Parallel()

	// arrange
	server := newTLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	client, err := authority.NewHTTPClient(writeCAFile(t, server))
	require.NoError(t, err)

	// act
	response, err := client.Get(server.URL)

	// assert
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	assert.Equal(t, http.StatusNoContent, response.StatusCode)
	assert.Equal(t, 2, response.ProtoMajor)
}

func TestHTTPClientRefusesAServerThatAnotherCASigned(t *testing.T) {
	t.Parallel()

	// arrange
	server := newTLSServer(t, http.NotFoundHandler())
	client, err := authority.NewHTTPClient(writeOtherCAFile(t))
	require.NoError(t, err)

	// act
	_, err = client.Get(server.URL) //nolint:bodyclose // The call fails, so there is no body.

	// assert
	require.ErrorContains(t, err, "certificate")
}

func TestHTTPClientDoesNotFollowRedirects(t *testing.T) {
	t.Parallel()

	// arrange
	followed := make(chan struct{}, 1)
	server := newTLSServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed <- struct{}{}

			return
		}

		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	client, err := authority.NewHTTPClient(writeCAFile(t, server))
	require.NoError(t, err)

	// act
	_, err = client.Get(server.URL) //nolint:bodyclose // The call fails, so there is no body.

	// assert
	require.ErrorContains(t, err, "doesn't redirect")
	assert.Empty(t, followed)
}

func TestHTTPClientNeedsACAFileWithACertificate(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()
	missing := filepath.Join(directory, "missing.pem")
	empty := filepath.Join(directory, "empty.pem")
	require.NoError(t, os.WriteFile(empty, []byte("no certificate here\n"), 0o600))

	tests := map[string]struct {
		file    string
		message string
	}{
		"missing file":        {file: missing, message: "reading the authority's CA: open " + missing},
		"file without a cert": {file: empty, message: "reading the authority's CA: " + empty + " holds no PEM certificate"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// act
			_, err := authority.NewHTTPClient(test.file)

			// assert
			require.ErrorContains(t, err, test.message)
		})
	}
}

func newTLSServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()

	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)

	return server
}

// writeOtherCAFile writes a CA that signed no server's certificate.
func writeOtherCAFile(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "other CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	return writePEM(t, der)
}

// writeCAFile writes the server's self-signed certificate as the CA to trust.
func writeCAFile(t *testing.T, server *httptest.Server) string {
	t.Helper()

	return writePEM(t, server.Certificate().Raw)
}

func writePEM(t *testing.T, certificate []byte) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), "ca.pem")
	contents := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate})
	require.NoError(t, os.WriteFile(file, contents, 0o600))

	return file
}
