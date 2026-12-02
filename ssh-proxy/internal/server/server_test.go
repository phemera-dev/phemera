package server_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/ssh-proxy/internal/config"
	"github.com/phemera-dev/phemera/ssh-proxy/internal/server"
)

func TestRunTellsSystemdWhenItListensAndWhenItStops(t *testing.T) {
	// arrange
	socket := listenAsSystemd(t)
	ctx, cancel := context.WithCancel(context.Background())
	runErrorChan := make(chan error, 1)

	// act
	go func() {
		runErrorChan <- server.Run(ctx, testConfig(t, "127.0.0.1:0"))
	}()

	ready := receive(t, socket)

	cancel()

	stopping := receive(t, socket)

	// assert
	assert.Equal(t, "READY=1", ready)
	assert.Equal(t, "STOPPING=1", stopping)
	require.NoError(t, <-runErrorChan)
}

func TestRunFailsWhenTheListenAddressIsTaken(t *testing.T) {
	// arrange
	socket := listenAsSystemd(t)

	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })

	// act
	err = server.Run(context.Background(), testConfig(t, taken.Addr().String()))

	// assert
	require.Error(t, err)
	require.NoError(t, socket.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
	_, _, err = socket.ReadFrom(make([]byte, 64))
	assert.ErrorIs(t, err, os.ErrDeadlineExceeded)
}

// listenAsSystemd opens a socket that stands in for systemd's and points
// NOTIFY_SOCKET at it.
func TestRunFailsWithoutTheAuthorityCA(t *testing.T) {
	// arrange
	cfg := testConfig(t, "127.0.0.1:0")
	cfg.Authority.CAFile = filepath.Join(t.TempDir(), "missing.pem")

	// act
	err := server.Run(context.Background(), cfg)

	// assert
	require.ErrorContains(t, err, "reading the authority's CA: open "+cfg.Authority.CAFile)
}

// testConfig returns settings for an ssh-proxy on address, with a CA file
// that holds a certificate.
func testConfig(t *testing.T, address string) config.Config {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	caFile := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))

	return config.Config{
		ListenAddress: address,
		Authority:     config.Authority{Address: "https://127.0.0.1:8081", CAFile: caFile},
	}
}

func listenAsSystemd(t *testing.T) net.PacketConn {
	t.Helper()

	// A path under t.TempDir contains the test's name and can exceed the
	// limit for Unix socket paths, which is 104 bytes on macOS.
	dir, err := os.MkdirTemp("", "notify")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	path := filepath.Join(dir, "socket")
	socket, err := net.ListenPacket("unixgram", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = socket.Close() })

	t.Setenv("NOTIFY_SOCKET", path)

	return socket
}

func receive(t *testing.T, socket net.PacketConn) string {
	t.Helper()

	require.NoError(t, socket.SetReadDeadline(time.Now().Add(5*time.Second)))

	buffer := make([]byte, 64)
	n, _, err := socket.ReadFrom(buffer)
	require.NoError(t, err)

	return string(buffer[:n])
}
