// Package systemdtest provides test helpers for services that notify systemd.
package systemdtest

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Listen opens a socket that stands in for systemd's and points
// NOTIFY_SOCKET at it.
func Listen(t testing.TB) net.PacketConn {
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

// Receive returns the next message that arrives on socket. It fails the test
// if none arrives within five seconds.
func Receive(t testing.TB, socket net.PacketConn) string {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second) //nolint:forbidigo // Only tests import this package.
	require.NoError(t, socket.SetReadDeadline(deadline))

	var buffer [64]byte

	n, _, err := socket.ReadFrom(buffer[:])
	require.NoError(t, err)

	return string(buffer[:n])
}
