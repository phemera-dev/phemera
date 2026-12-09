package server

import (
	"context"
	"log/slog"
	"time"
)

// A value may go once it is an hour old and has to be gone after two.
const unreferencedSecretsInterval = 15 * time.Minute

type unreferencedSecretRemover interface {
	Remove(ctx context.Context) (int, error)
}

func removeUnreferencedSecrets(
	ctx context.Context,
	remover unreferencedSecretRemover,
	interval time.Duration,
) (stopAndWait func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for ctx.Err() == nil {
			removed, err := remover.Remove(ctx)

			switch {
			case ctx.Err() != nil:
			case err != nil:
				slog.Error("removing the stored secrets that no asset refers to", "error", err)
			case removed > 0:
				slog.Info("removed the stored secrets that no asset refers to", "count", removed)
			}

			select {
			case <-ctx.Done():
			case <-ticker.C:
			}
		}
	}()

	return func() {
		cancel()
		<-done
	}
}
