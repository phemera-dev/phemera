package server_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/session-gateway/internal/config"
	"github.com/phemera-dev/phemera/session-gateway/internal/server"
)

func TestRunTellsSystemdWhenItListensAndWhenItStops(t *testing.T) {
	// arrange
	socket := listenAsSystemd(t)
	certFile, keyFile := writeKeyPair(t)
	cfg := config.Config{
		ListenAddress: "127.0.0.1:0",
		TLS:           config.TLS{CertFile: certFile, KeyFile: keyFile},
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErrorChan := make(chan error, 1)

	// act
	go func() {
		runErrorChan <- server.Run(ctx, cfg)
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
	certFile, keyFile := writeKeyPair(t)

	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })

	cfg := config.Config{
		ListenAddress: taken.Addr().String(),
		TLS:           config.TLS{CertFile: certFile, KeyFile: keyFile},
	}

	// act
	err = server.Run(context.Background(), cfg)

	// assert
	require.Error(t, err)
	require.NoError(t, socket.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
	_, _, err = socket.ReadFrom(make([]byte, 64))
	assert.ErrorIs(t, err, os.ErrDeadlineExceeded)
}

func TestRunFailsAtAMissingKeyFileAndNamesIt(t *testing.T) {
	t.Parallel()

	// arrange
	certFile, _ := writeKeyPair(t)
	missingKeyFile := filepath.Join(t.TempDir(), "tls.key")
	cfg := config.Config{TLS: config.TLS{CertFile: certFile, KeyFile: missingKeyFile}}

	// act
	err := server.Run(t.Context(), cfg)

	// assert
	require.ErrorContains(t, err, "loading the TLS certificate")
	assert.ErrorContains(t, err, missingKeyFile)
}

// listenAsSystemd opens a socket that stands in for systemd's and points
// NOTIFY_SOCKET at it.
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

func writeKeyPair(t *testing.T) (certFile, keyFile string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	directory := t.TempDir()
	certFile = filepath.Join(directory, "tls.crt")
	keyFile = filepath.Join(directory, "tls.key")

	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600))

	return certFile, keyFile
}
