// Command phemera is the command line interface for a phemera installation.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/phemera-dev/phemera/cli/internal/command"
	"github.com/phemera-dev/phemera/cli/internal/connections"
)

// A shell reports a process that a signal ended with 128 plus the signal's number.
const signalExitStatusBase = 128

// signalError is the cause of a context that ended because the process got a
// signal.
type signalError struct {
	signalNumber syscall.Signal
}

func (err signalError) Error() string {
	return "got the signal " + err.signalNumber.String()
}

func main() {
	root := command.New(connections.NewStore())

	ctx := cancelOnSignal(context.Background())

	err := root.Run(ctx, os.Args)
	if err != nil {
		cause, gotSignal := errors.AsType[signalError](context.Cause(ctx))
		if gotSignal && errors.Is(err, context.Canceled) {
			endBySignal(cause.signalNumber)
		}

		message := command.Message(err)
		if message != "" {
			fmt.Fprintf(os.Stderr, "Error: %s\n", message)
		}

		os.Exit(command.ExitStatus(err))
	}
}

// cancelOnSignal returns a context that ends when the process gets SIGINT or
// SIGTERM, with a signalError as its cause. A signal that was ignored when
// phemera started stays ignored.
func cancelOnSignal(parent context.Context) context.Context {
	ctx, cancel := context.WithCancelCause(parent)
	signals := make(chan os.Signal, 1)

	for _, signalNumber := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		// A shell without job control starts a background command with SIGINT ignored.
		if !signal.Ignored(signalNumber) {
			signal.Notify(signals, signalNumber)
		}
	}

	go func() {
		signalNumber, _ := (<-signals).(syscall.Signal)

		// Stop restores Go's default for the signals, so a second one ends the process.
		signal.Stop(signals)

		cancel(signalError{signalNumber: signalNumber})
	}()

	return ctx
}

// endBySignal ends the process the way the signal ends a process that doesn't
// catch it.
func endBySignal(signalNumber syscall.Signal) {
	// A shell stops a script on Ctrl-C only if the command it waits for died from SIGINT.
	process, err := os.FindProcess(os.Getpid())
	if err == nil && process.Signal(signalNumber) == nil {
		// The signal can arrive on another thread after Signal has returned.
		time.Sleep(time.Second)
	}

	// Windows can't send a signal.
	os.Exit(signalExitStatusBase + int(signalNumber))
}
