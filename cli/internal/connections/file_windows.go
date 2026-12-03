package connections

import (
	"context"
	"errors"
	"os"
	"syscall"
	"time"
)

// The syscall package has no name for Windows error 32, ERROR_SHARING_VIOLATION.
const errSharingViolation = syscall.Errno(32)

const (
	inUseWaitLimit = 2 * time.Second
	inUsePause     = 10 * time.Millisecond
)

// replaceFile renames temporaryPath to path. If another process has path
// open, it tries again for up to 2 seconds.
func replaceFile(temporaryPath, path string) error {
	// Windows refuses to rename onto a file that another process has open, such as a virus scanner.
	return retryWhileInUse(func() error {
		return os.Rename(temporaryPath, path)
	})
}

// readFileText returns the content of the file at path. If another process
// is replacing the file, it tries again for up to 2 seconds.
func readFileText(path string) ([]byte, error) {
	var fileText []byte

	// Windows refuses to open a file while a rename replaces it.
	err := retryWhileInUse(func() error {
		var err error

		fileText, err = os.ReadFile(path) //nolint:gosec // The path is the user's own configuration file.

		return err
	})

	return fileText, err
}

func retryWhileInUse(operation func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), inUseWaitLimit)
	defer cancel()

	for {
		err := operation()
		if !errors.Is(err, errSharingViolation) && !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			return err
		}

		select {
		case <-ctx.Done():
			return err
		case <-time.After(inUsePause):
		}
	}
}
