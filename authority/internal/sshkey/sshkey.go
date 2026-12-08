// Package sshkey checks the host keys of SSH hosts and the private keys that
// phemera logs in to them with.
package sshkey

import (
	"bytes"
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/phemera-dev/phemera/internal/secret"
)

var (
	// ErrPrivateKeyInvalid means a value isn't a private key in a format that
	// phemera reads.
	ErrPrivateKeyInvalid = errors.New("the SSH private key isn't a private key that phemera can read")
	// ErrPrivateKeyEncrypted means a private key needs a passphrase.
	ErrPrivateKeyEncrypted = errors.New("the SSH private key has a passphrase, which phemera can't use")
	// ErrHostKeyInvalid means a value isn't a public key that phemera can
	// read.
	ErrHostKeyInvalid = errors.New("the SSH host key isn't a public key that phemera can read")
)

// CheckHostKey returns ErrHostKeyInvalid unless hostKey contains a single
// public key as the key type and the key in base64, like "ssh-ed25519 AAAAC3...".
// A trailing comment and surrounding whitespace are allowed.
func CheckHostKey(hostKey string) error {
	_, err := parseHostKey(hostKey)

	return err
}

// SameHostKey reports whether the host keys a and b are the same public key.
// Both values must satisfy CheckHostKey. Comments and surrounding whitespace
// do not count when comparing keys.
func SameHostKey(a, b string) bool {
	keyA, err := parseHostKey(a)
	if err != nil {
		return false
	}

	keyB, err := parseHostKey(b)
	if err != nil {
		return false
	}

	return bytes.Equal(keyA.Marshal(), keyB.Marshal())
}

func parseHostKey(hostKey string) (ssh.PublicKey, error) {
	hostKey = strings.TrimSpace(hostKey)
	if strings.ContainsAny(hostKey, "\r\n") {
		return nil, ErrHostKeyInvalid
	}

	fields := strings.Fields(hostKey)
	if len(fields) < 2 {
		return nil, ErrHostKeyInvalid
	}

	key, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(hostKey))
	if err != nil || len(options) != 0 || len(rest) != 0 || fields[0] != key.Type() {
		return nil, ErrHostKeyInvalid
	}

	return key, nil
}

// CheckPrivateKey returns ErrPrivateKeyEncrypted for a private key that needs
// a passphrase, and ErrPrivateKeyInvalid for any other value that SSH can't
// log in with.
func CheckPrivateKey(privateKey secret.Bytes) error {
	_, err := ssh.ParsePrivateKey(privateKey.Reveal())

	var passphraseMissing *ssh.PassphraseMissingError
	if errors.As(err, &passphraseMissing) {
		return ErrPrivateKeyEncrypted
	}

	if err != nil {
		return ErrPrivateKeyInvalid
	}

	return nil
}
