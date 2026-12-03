//go:build !windows

package connections

import "os"

// replaceFile renames temporaryPath to path.
func replaceFile(temporaryPath, path string) error {
	return os.Rename(temporaryPath, path)
}

// readFileText returns the content of the file at path.
func readFileText(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:gosec // The path is the user's own configuration file.
}
