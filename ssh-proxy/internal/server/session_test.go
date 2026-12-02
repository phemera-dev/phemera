package server_test

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	authorityv1 "github.com/phemera-dev/phemera/gen/phemera/authority/v1"
	"github.com/phemera-dev/phemera/gen/phemera/authority/v1/authorityv1connect"
	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/server"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/sshtest"
)

const (
	validTicketID   = "4f1c2a7e-9d3b-4c8a-b5e6-1a2b3c4d5e6f"
	refusedTicketID = "0b9e8d7c-6a5f-4e3d-8c2b-1a0f9e8d7c6b"
	assetUser       = "deploy"
	assetPassword   = "the asset's password"
)

func TestSessionWithATicketForAnAssetReachesTheAssetsHostAsTheAssetsUser(t *testing.T) {
	// arrange
	host := sshtest.Start(t, assetUser, secret.New(assetPassword))
	address := runProxy(t, host)
	client := connectToProxy(t, address, validTicketID)

	session, err := client.NewSession()
	require.NoError(t, err)

	// act
	output, err := session.Output("hello")

	// assert
	require.NoError(t, err)
	assert.Equal(t, "hello\n", string(output))
	assert.Equal(t, 1, host.Connections())
}

func TestSessionWithATicketThatTheAuthorityRefusesReachesNoHost(t *testing.T) {
	// arrange
	host := sshtest.Start(t, assetUser, secret.New(assetPassword))
	address := runProxy(t, host)
	client := connectToProxy(t, address, refusedTicketID)

	// act
	_, err := client.NewSession()

	// assert
	var openErr *ssh.OpenChannelError

	require.ErrorAs(t, err, &openErr)
	assert.Equal(t, ssh.ConnectionFailed, openErr.Reason)
	assert.Equal(t, 0, host.Connections())
}

// runProxy runs the ssh-proxy until the test ends, with an authority that
// names host for validTicketID and refuses every other ticket. It returns
// the ssh-proxy's address once it listens.
func runProxy(t *testing.T, host *sshtest.Host) string {
	t.Helper()

	_, handler := authorityv1connect.NewGatewaySessionServiceHandler(&authorityForHost{host: host})
	authorityServer := httptest.NewUnstartedServer(handler)
	authorityServer.EnableHTTP2 = true
	authorityServer.StartTLS()
	t.Cleanup(authorityServer.Close)

	caFile := filepath.Join(t.TempDir(), "ca.pem")
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: authorityServer.Certificate().Raw})
	require.NoError(t, os.WriteFile(caFile, caPEM, 0o600))

	cfg := testConfig(t, freeAddress(t))
	cfg.Authority.Address = authorityServer.URL
	cfg.Authority.CAFile = caFile

	socket := listenAsSystemd(t)
	ctx, cancel := context.WithCancel(context.Background())
	ran := make(chan error, 1)

	go func() {
		ran <- server.Run(ctx, cfg)
	}()

	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-ran)
	})

	require.Equal(t, "READY=1", receive(t, socket))

	return cfg.ListenAddress
}

// freeAddress returns a local address with a port that nothing listens on.
func freeAddress(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	return address
}

// connectToProxy sends the ssh-proxy a ticket for ticketID and a new key, and
// opens an SSH connection with that key.
func connectToProxy(t *testing.T, address, ticketID string) *ssh.Client {
	t.Helper()

	key := sshtest.NewSigner(t)

	connection, err := net.DialTimeout("tcp", address, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })

	_, err = io.WriteString(connection, fmt.Sprintf("phemera-session-v1 %s.%s\n", ticketID, ssh.FingerprintSHA256(key.PublicKey())))
	require.NoError(t, err)

	clientConn, channels, requests, err := ssh.NewClientConn(connection, address, &ssh.ClientConfig{
		User: "ignored",
		Auth: []ssh.AuthMethod{ssh.PublicKeys(key)},
		// The ssh-proxy creates a new host key every time it starts.
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // The test doesn't check the ssh-proxy's key.
		Timeout:         5 * time.Second,
	})
	require.NoError(t, err)

	client := ssh.NewClient(clientConn, channels, requests)

	t.Cleanup(func() { _ = client.Close() })

	return client
}

// authorityForHost answers like the authority's GatewaySessionService for one
// asset on host.
type authorityForHost struct {
	host *sshtest.Host
}

func (a *authorityForHost) PrepareSession(
	_ context.Context,
	req *connect.Request[authorityv1.PrepareSessionRequest],
) (*connect.Response[authorityv1.PrepareSessionResponse], error) {
	if req.Msg.GetTicket() != validTicketID {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("the ticket is unknown, expired or already redeemed"))
	}

	return connect.NewResponse(&authorityv1.PrepareSessionResponse{
		SessionId: "0f0e0d0c-0b0a-4908-8706-050403020100",
		Host:      a.host.Address,
		Port:      uint32(a.host.Port),
		UserName:  assetUser,
		HostKey:   a.host.HostKey,
	}), nil
}

func (a *authorityForHost) IssueSessionCredential(
	_ context.Context,
	req *connect.Request[authorityv1.IssueSessionCredentialRequest],
) (*connect.Response[authorityv1.IssueSessionCredentialResponse], error) {
	if req.Msg.GetObservedHostKey() != a.host.HostKey {
		return nil, connect.NewError(connect.CodePermissionDenied, errors.New("the host presented another key than the asset's host key"))
	}

	return connect.NewResponse(&authorityv1.IssueSessionCredentialResponse{
		Credential: &authorityv1.IssueSessionCredentialResponse_Password{Password: assetPassword},
	}), nil
}
