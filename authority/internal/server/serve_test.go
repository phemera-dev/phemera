package server

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/phemera-dev/phemera/internal/systemd"
	"github.com/phemera-dev/phemera/internal/systemd/systemdtest"
)

func TestServeTellsSystemdWhenReadyAndStopping(t *testing.T) {
	// arrange
	socket := systemdtest.Listen(t)
	notifier := openNotifier(t)
	ctx, cancel := context.WithCancel(context.Background())
	server := &http.Server{ReadHeaderTimeout: time.Second}
	servers := map[string]listeningServer{"api": {server: server, listener: listenOnAnyPort(t)}}
	serveErrorChan := make(chan error, 1)

	// act
	go func() {
		serveErrorChan <- serve(ctx, notifier, servers, shutdownTimeout)
	}()

	ready := systemdtest.Receive(t, socket)

	cancel()

	stopping := systemdtest.Receive(t, socket)

	// assert
	assert.Equal(t, "READY=1", ready)
	assert.Equal(t, "STOPPING=1", stopping)
	require.NoError(t, <-serveErrorChan)
}

func TestListenFailsWhenAnAddressIsTaken(t *testing.T) {
	// arrange
	taken := listenOnAnyPort(t)

	// act
	_, err := listen(context.Background(), map[string]*http.Server{"api": {Addr: taken.Addr().String()}})

	// assert
	require.Error(t, err)
}

func TestServeCancelsRequestsThatOutlastTheShutdownTimeout(t *testing.T) {
	// arrange
	socket := systemdtest.Listen(t)
	notifier := openNotifier(t)
	ctx, cancel := context.WithCancel(context.Background())
	listener := listenOnAnyPort(t)
	started := make(chan struct{})
	canceled := make(chan struct{})

	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(canceled)
	})

	serveErrorChan := make(chan error, 1)

	server := &http.Server{Handler: handler, ReadHeaderTimeout: time.Second}
	servers := map[string]listeningServer{"api": {server: server, listener: listener}}

	go func() {
		serveErrorChan <- serve(ctx, notifier, servers, 100*time.Millisecond)
	}()

	require.Equal(t, "READY=1", systemdtest.Receive(t, socket))

	go func() {
		response, err := http.Get("http://" + listener.Addr().String())
		if err == nil {
			_ = response.Body.Close()
		}
	}()

	<-started

	// act
	cancel()

	// assert
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("the request's context wasn't canceled")
	}

	require.ErrorIs(t, <-serveErrorChan, context.DeadlineExceeded)
}

func openNotifier(t testing.TB) *systemd.Notifier {
	t.Helper()

	notifier, err := systemd.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _ = notifier.Close() })

	return notifier
}

func listenOnAnyPort(t testing.TB) net.Listener {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	return listener
}
