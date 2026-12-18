package systemd_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/systemd"
	"github.com/phemera-dev/phemera/internal/systemd/systemdtest"
)

func TestReadyTellsSystemdThatTheServiceIsReady(t *testing.T) {
	// arrange
	socket := systemdtest.Listen(t)
	notifier := openNotifier(t)

	// act
	err := notifier.Ready()

	// assert
	require.NoError(t, err)
	assert.Equal(t, "READY=1", systemdtest.Receive(t, socket))
}

func TestStoppingTellsSystemdThatTheServiceStops(t *testing.T) {
	// arrange
	socket := systemdtest.Listen(t)
	notifier := openNotifier(t)

	// act
	err := notifier.Stopping()

	// assert
	require.NoError(t, err)
	assert.Equal(t, "STOPPING=1", systemdtest.Receive(t, socket))
}

func TestOpenSucceedsOutsideSystemd(t *testing.T) {
	// arrange
	t.Setenv("NOTIFY_SOCKET", "")

	// act
	notifier, err := systemd.Open()

	// assert
	require.NoError(t, err)
	assert.NotNil(t, notifier)
}

func TestOpenFailsWhenNotifySocketIsNotASocket(t *testing.T) {
	// arrange
	notASocket := filepath.Join(t.TempDir(), "socket")
	require.NoError(t, os.WriteFile(notASocket, nil, 0o600))
	t.Setenv("NOTIFY_SOCKET", notASocket)

	// act
	_, err := systemd.Open()

	// assert
	require.ErrorContains(t, err, "connecting to systemd")
}

func openNotifier(t *testing.T) *systemd.Notifier {
	t.Helper()

	notifier, err := systemd.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _ = notifier.Close() })

	return notifier
}
