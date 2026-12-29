package sshsession

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/The127/go-random"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/phemera-dev/phemera/internal/secret"
	"github.com/phemera-dev/phemera/internal/ticket"
)

// proxy stands in for the TLS gateway and SSH worker. It serves a shell that
// writes back what it reads after accepting CONNECT.
type proxy struct {
	address   string
	tlsConfig *tls.Config
	// exitStatus is the status that a shell ends with.
	exitStatus uint32
	// refuseSessions makes the proxy refuse every session.
	refuseSessions bool

	// authorization gets the CONNECT Authorization header.
	authorization chan string
	// keyFingerprint gets the SHA256 fingerprint of the key that the client
	// logged in with.
	keyFingerprint chan string
}

func startProxy(t *testing.T) *proxy {
	t.Helper()

	_, private, err := ed25519.GenerateKey(random.NewCryptoRandom().Reader())
	require.NoError(t, err)

	hostKey, err := ssh.NewSignerFromKey(private)
	require.NoError(t, err)

	served := &proxy{
		authorization:  make(chan string, 1),
		keyFingerprint: make(chan string, 1),
	}
	served.address, served.tlsConfig = testGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Header.Get("Authorization") != "Bearer "+ticketID {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		served.authorization <- r.Header.Get("Authorization")

		connection, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)

			return
		}

		defer func() { _ = connection.Close() }()

		if _, err := io.WriteString(connection, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			t.Error(err)

			return
		}

		// SSH permits pre-banner lines, so explicitly require the first line to
		// be SSH rather than the old worker preamble.
		if err := connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Error(err)

			return
		}

		line, err := buffered.ReadString('\n')
		if err != nil || !strings.HasPrefix(line, "SSH-2.0-") {
			t.Error("expected SSH immediately after CONNECT, without a preamble")

			return
		}

		if err := connection.SetReadDeadline(time.Time{}); err != nil {
			t.Error(err)

			return
		}

		served.serve(&bufferedConn{Conn: connection, reader: io.MultiReader(strings.NewReader(line), buffered.Reader)}, hostKey)
	})

	return served
}

func (p *proxy) serve(connection net.Conn, hostKey ssh.Signer) {
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			return &ssh.Permissions{Extensions: map[string]string{"fingerprint": ssh.FingerprintSHA256(key)}}, nil
		},
	}
	config.AddHostKey(hostKey)

	sshConnection, channels, requests, err := ssh.NewServerConn(connection, config)
	if err != nil {
		return
	}

	p.keyFingerprint <- sshConnection.Permissions.Extensions["fingerprint"]

	go ssh.DiscardRequests(requests)

	for newChannel := range channels {
		if p.refuseSessions {
			_ = newChannel.Reject(ssh.Prohibited, "no sessions")

			continue
		}

		channel, channelRequests, err := newChannel.Accept()
		if err != nil {
			return
		}

		for request := range channelRequests {
			_ = request.Reply(request.Type == "shell", nil)

			if request.Type == "shell" {
				break
			}
		}

		_, _ = io.Copy(channel, channel)
		_, _ = channel.SendRequest("exit-status", false, binary.BigEndian.AppendUint32(nil, p.exitStatus))
		_ = channel.Close()
	}
}

// bufferedConn preserves bytes buffered by the HTTP server.
type bufferedConn struct {
	net.Conn

	reader io.Reader
}

func (c *bufferedConn) Read(buffer []byte) (int, error) {
	return c.reader.Read(buffer)
}

const ticketID = "9a735bfb-9035-4e07-977d-5f5a6939595b"

func runSession(t *testing.T, address string, config *tls.Config, in string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	err := runWithTLS(context.Background(), random.NewCryptoRandom(), address, secret.New(ticketID), Streams{
		In:  strings.NewReader(in),
		Out: &out,
		Err: io.Discard,
	}, config)

	return out.String(), err
}

func TestRunRejectsInvalidTicketBeforeDialing(t *testing.T) {
	invalid := secret.New(ticketID + "\nextra")
	err := Run(context.Background(), random.NewCryptoRandom(), "", invalid, Streams{})

	require.ErrorIs(t, err, ticket.ErrInvalid)
	assert.NotContains(t, err.Error(), ticketID)
}

func TestRunSendsTheTicketAndAuthenticatesWithAnSSHKey(t *testing.T) {
	served := startProxy(t)

	_, err := runSession(t, served.address, served.tlsConfig, "")

	require.NoError(t, err)
	assert.Equal(t, "Bearer "+ticketID, <-served.authorization)
	assert.NotEmpty(t, <-served.keyFingerprint)
}

func TestRunRelaysTheInputToTheShellAndTheShellsOutputBack(t *testing.T) {
	served := startProxy(t)

	out, err := runSession(t, served.address, served.tlsConfig, "whoami\n")

	require.NoError(t, err)
	assert.Equal(t, "whoami\n", out)
}

func TestRunReturnsTheExitStatusOfAShellThatEndsWithAFailure(t *testing.T) {
	served := startProxy(t)
	served.exitStatus = 3

	_, err := runSession(t, served.address, served.tlsConfig, "")

	var exitErr *ExitError

	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.Status)
}

func TestRunFailsWhenTheProxyRefusesTheSession(t *testing.T) {
	served := startProxy(t)
	served.refuseSessions = true

	_, err := runSession(t, served.address, served.tlsConfig, "")

	assert.ErrorContains(t, err, "opening the session")
}

func TestRunFailsWhenNothingListensAtTheAddress(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	_, err = runSession(t, address, &tls.Config{MinVersion: tls.VersionTLS12}, "")

	assert.ErrorContains(t, err, "connecting to the session-gateway at ")
}

func TestRunStopsWhenTheContextEnds(t *testing.T) {
	served := startProxy(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	in, closeInput := io.Pipe()

	defer func() {
		_ = closeInput.Close()
	}()

	failed := make(chan error, 1)

	go func() {
		failed <- runWithTLS(ctx, random.NewCryptoRandom(), served.address, secret.New(ticketID), Streams{
			In:  in,
			Out: io.Discard,
			Err: io.Discard,
		}, served.tlsConfig)
	}()

	select {
	case <-served.keyFingerprint:
	case <-time.After(5 * time.Second):
		t.Fatal("SSH authentication did not complete")
	}

	cancel()

	err := <-failed
	require.ErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, served.address)
}

func TestSSHHandshakeDeadline(t *testing.T) {
	for _, tc := range []struct {
		name          string
		parentTimeout time.Duration
		sshTimeout    time.Duration
	}{
		{name: "handshake timeout", parentTimeout: 5 * time.Second, sshTimeout: 100 * time.Millisecond},
		{name: "earlier caller deadline", parentTimeout: 100 * time.Millisecond, sshTimeout: 5 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			address, config := testGateway(t, func(w http.ResponseWriter, _ *http.Request) {
				conn, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Error(err)

					return
				}

				defer func() { _ = conn.Close() }()

				// Bound the test server even if the client's deadline is broken.
				if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
					t.Error(err)

					return
				}

				if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
					t.Error(err)

					return
				}

				// Accept the CONNECT tunnel but never send an SSH banner.
				_, _ = io.Copy(io.Discard, conn)
			})

			connection, err := dialGateway(context.Background(), address, secret.New(ticketID), config)
			require.NoError(t, err)

			defer func() { _ = connection.Close() }()

			ctx, cancel := context.WithTimeout(context.Background(), tc.parentTimeout)
			defer cancel()

			started := time.Now()

			client, err := newSSHClient(ctx, connection, address, &ssh.ClientConfig{
				User:            userName,
				HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // The test server never presents a host key.
			}, tc.sshTimeout)
			if client != nil {
				_ = client.Close()
			}

			require.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Less(t, time.Since(started), 2*time.Second, "handshake must time out before the test server closes")
			assert.ErrorContains(t, err, address)
			assert.ErrorContains(t, err, "logging in to the ssh-proxy")
		})
	}
}

// deadlineConn records the deadlines imposed on an already established tunnel.
type deadlineConn struct {
	net.Conn
	deadlines []time.Time
}

func (c *deadlineConn) SetDeadline(deadline time.Time) error {
	c.deadlines = append(c.deadlines, deadline)

	return c.Conn.SetDeadline(deadline)
}

func TestSSHHandshakeClearsDeadline(t *testing.T) {
	served := startProxy(t)

	connection, err := dialGateway(context.Background(), served.address, secret.New(ticketID), served.tlsConfig)
	require.NoError(t, err)

	defer func() { _ = connection.Close() }()

	tracked := &deadlineConn{Conn: connection}
	key, err := generateKey(random.NewCryptoRandom())
	require.NoError(t, err)

	client, err := newSSHClient(context.Background(), tracked, served.address, &ssh.ClientConfig{
		User:            userName,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(key)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // The test proxy generates a fresh host key.
	}, sshHandshakeTimeout)
	require.NoError(t, err)

	defer func() { _ = client.Close() }()

	require.Len(t, tracked.deadlines, 2)
	assert.False(t, tracked.deadlines[0].IsZero())
	assert.True(t, tracked.deadlines[1].IsZero())

	session, err := client.NewSession()
	require.NoError(t, err)

	defer func() { _ = session.Close() }()
}

func TestRunContextDeadlineIncludesGatewayAddress(t *testing.T) {
	address, config := testGateway(t, func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := runWithTLS(ctx, random.NewCryptoRandom(), address, secret.New(ticketID), Streams{}, config)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.ErrorContains(t, err, address)
	assert.NotContains(t, err.Error(), ticketID)
}
