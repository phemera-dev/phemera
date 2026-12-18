package main

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// With this variable set, the test binary runs phemera with its arguments.
const runPhemeraVariable = "PHEMERA_TEST_RUN_PHEMERA"

const phemeraTimeout = 30 * time.Second

func TestMain(m *testing.M) {
	if os.Getenv(runPhemeraVariable) != "" {
		main()

		return
	}

	os.Exit(m.Run())
}

func TestASignalAtThePasswordPromptTurnsEchoBackOn(t *testing.T) {
	t.Parallel()

	for name, signalNumber := range map[string]syscall.Signal{
		"SIGINT":  syscall.SIGINT,
		"SIGTERM": syscall.SIGTERM,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			keyboard, terminal := openPseudoTerminal(t)

			phemera := loginCommand(t)
			phemera.Stdin = terminal
			// phemera writes its prompts to its controlling terminal, and a new session has none.
			phemera.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

			require.NoError(t, phemera.Start())

			_, err := keyboard.WriteString("alice\n")
			require.NoError(t, err)

			require.Eventually(t, func() bool {
				return !echoIsOn(t, terminal)
			}, phemeraTimeout, 10*time.Millisecond, "phemera never asked for the password")

			// act
			require.NoError(t, phemera.Process.Signal(signalNumber))

			_ = phemera.Wait()

			// assert
			assert.True(t, echoIsOn(t, terminal), "the terminal still doesn't echo after phemera ended")
		})
	}
}

func TestPhemeraDiesFromASignalWithoutAMessage(t *testing.T) {
	t.Parallel()

	for name, signalNumber := range map[string]syscall.Signal{
		"SIGINT":  syscall.SIGINT,
		"SIGTERM": syscall.SIGTERM,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// arrange
			phemera := loginCommand(t)

			// The pipe stays open, so phemera waits for the user name.
			_, err := phemera.StdinPipe()
			require.NoError(t, err)

			stderr, err := phemera.StderrPipe()
			require.NoError(t, err)

			require.NoError(t, phemera.Start())

			output := bufio.NewReader(stderr)

			firstLine, err := output.ReadString('\n')
			require.NoError(t, err)
			require.Contains(t, firstLine, "Signing in at")

			// act
			require.NoError(t, phemera.Process.Signal(signalNumber))

			message, err := io.ReadAll(output)
			require.NoError(t, err)

			_ = phemera.Wait()

			// assert
			status, isWaitStatus := phemera.ProcessState.Sys().(syscall.WaitStatus)
			require.True(t, isWaitStatus)
			assert.Equal(t, signalNumber, status.Signal())
			assert.Empty(t, string(message))
		})
	}
}

// loginCommand returns a phemera login that isn't started yet. It asks for a
// user name and a password.
func loginCommand(t *testing.T) *exec.Cmd {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), phemeraTimeout)
	t.Cleanup(cancel)

	phemera := exec.CommandContext(ctx, os.Args[0], "login", "http://127.0.0.1:1", "--print-token") //nolint:gosec // The test binary starts itself.

	phemera.Env = append(os.Environ(), runPhemeraVariable+"=1")

	return phemera
}

// openPseudoTerminal returns the two ends of a new pseudo-terminal. What the
// test writes to keyboard is what a person types at terminal.
func openPseudoTerminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	keyboard, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = keyboard.Close()
	})

	keyboardFD := int(keyboard.Fd()) //nolint:gosec // A file descriptor fits in an int.

	// A new pseudo-terminal is locked until its first user unlocks it.
	require.NoError(t, unix.IoctlSetPointerInt(keyboardFD, unix.TIOCSPTLCK, 0))

	number, err := unix.IoctlGetUint32(keyboardFD, unix.TIOCGPTN)
	require.NoError(t, err)

	terminal, err := os.OpenFile("/dev/pts/"+strconv.FormatUint(uint64(number), 10), os.O_RDWR|syscall.O_NOCTTY, 0)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = terminal.Close()
	})

	return keyboard, terminal
}

func echoIsOn(t *testing.T, terminal *os.File) bool {
	t.Helper()

	state, err := unix.IoctlGetTermios(int(terminal.Fd()), unix.TCGETS) //nolint:gosec // A file descriptor fits in an int.

	return assert.NoError(t, err) && state.Lflag&unix.ECHO != 0
}
