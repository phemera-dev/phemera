package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

// The default logger is global, so these tests don't run in parallel.

func TestRemoveUnreferencedSecretsRemovesAtOnceAndThenAfterEachInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		start := time.Now()
		remover := &fakeRemover{}

		// act
		stop := removeUnreferencedSecrets(t.Context(), remover, 15*time.Minute)
		time.Sleep(31 * time.Minute)
		stop()

		// assert
		assert.Equal(t, []time.Duration{0, 15 * time.Minute, 30 * time.Minute}, remover.calledAfter(start))
	})
}

func TestRemoveUnreferencedSecretsGoesOnAfterAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		captureLogs(t)

		start := time.Now()
		remover := &fakeRemover{errs: []error{errors.New("the database is gone")}}

		// act
		stop := removeUnreferencedSecrets(t.Context(), remover, 15*time.Minute)
		time.Sleep(16 * time.Minute)
		stop()

		// assert
		assert.Equal(t, []time.Duration{0, 15 * time.Minute}, remover.calledAfter(start))
	})
}

func TestRemoveUnreferencedSecretsLogsAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		logs := captureLogs(t)
		remover := &fakeRemover{errs: []error{errors.New("the database is gone")}}

		// act
		stop := removeUnreferencedSecrets(t.Context(), remover, 15*time.Minute)

		synctest.Wait()
		stop()

		// assert
		assert.Contains(t, logs.String(), "level=ERROR")
		assert.Contains(t, logs.String(), "the database is gone")
	})
}

func TestRemoveUnreferencedSecretsLogsHowManyValuesItRemoved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		logs := captureLogs(t)
		remover := &fakeRemover{removed: 3}

		// act
		stop := removeUnreferencedSecrets(t.Context(), remover, 15*time.Minute)

		synctest.Wait()
		stop()

		// assert
		assert.Contains(t, logs.String(), "level=INFO")
		assert.Contains(t, logs.String(), "count=3")
	})
}

func TestRemoveUnreferencedSecretsLogsNothingWhenItRemovedNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		logs := captureLogs(t)
		remover := &fakeRemover{}

		// act
		stop := removeUnreferencedSecrets(t.Context(), remover, 15*time.Minute)

		synctest.Wait()
		stop()

		// assert
		assert.Empty(t, logs.String())
	})
}

func TestRemoveUnreferencedSecretsStopsWhenItsContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		start := time.Now()
		remover := &fakeRemover{}
		ctx, cancel := context.WithCancel(t.Context())
		stop := removeUnreferencedSecrets(ctx, remover, 15*time.Minute)

		synctest.Wait()

		// act
		cancel()
		time.Sleep(time.Hour)
		stop()

		// assert
		assert.Equal(t, []time.Duration{0}, remover.calledAfter(start))
	})
}

func TestStopOfRemoveUnreferencedSecretsWaitsForTheRunningRemoval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		remover := &fakeRemover{untilCanceled: true}
		stop := removeUnreferencedSecrets(t.Context(), remover, 15*time.Minute)

		synctest.Wait()

		// act
		stop()

		// assert
		assert.True(t, remover.returned)
	})
}

func TestRemoveUnreferencedSecretsDoesNotLogTheFailureOfARemovalThatItsStopEnded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// arrange
		logs := captureLogs(t)
		remover := &fakeRemover{untilCanceled: true}
		stop := removeUnreferencedSecrets(t.Context(), remover, 15*time.Minute)

		synctest.Wait()

		// act
		stop()

		// assert
		assert.Empty(t, logs.String())
	})
}

type fakeRemover struct {
	calls         []time.Time
	errs          []error
	removed       int
	untilCanceled bool
	returned      bool
}

func (f *fakeRemover) Remove(ctx context.Context) (int, error) {
	f.calls = append(f.calls, time.Now())

	if f.untilCanceled {
		<-ctx.Done()

		f.returned = true

		return 0, ctx.Err()
	}

	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]

		return 0, err
	}

	return f.removed, nil
}

func (f *fakeRemover) calledAfter(start time.Time) []time.Duration {
	after := make([]time.Duration, 0, len(f.calls))

	for _, call := range f.calls {
		after = append(after, call.Sub(start))
	}

	return after
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logs bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return &logs
}
