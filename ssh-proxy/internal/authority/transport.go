package authority

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"
)

// callTimeout limits a call that the caller's context doesn't limit
// earlier.
const callTimeout = 10 * time.Second

// NewHTTPClient returns a client for the authority's internal API. It trusts
// only the CA certificates in the PEM file caFile, not the system's, speaks
// TLS 1.3, uses no HTTP proxy and doesn't follow redirects, so a call never
// goes anywhere but the authority. A call takes at most 10 seconds. It reads
// caFile once.
func NewHTTPClient(caFile string) (*http.Client, error) {
	contents, err := os.ReadFile(caFile) //nolint:gosec // The operator sets the path.
	if err != nil {
		return nil, fmt.Errorf("reading the authority's CA: %w", err)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(contents) {
		return nil, fmt.Errorf("reading the authority's CA: %s holds no PEM certificate", caFile)
	}

	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)

	return &http.Client{
		Timeout: callTimeout,
		Transport: &http.Transport{
			Protocols: &protocols,
			TLSClientConfig: &tls.Config{
				RootCAs:    pool,
				MinVersion: tls.VersionTLS13,
			},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errNoRedirects
		},
	}, nil
}

var errNoRedirects = errors.New("the authority's internal API doesn't redirect")
