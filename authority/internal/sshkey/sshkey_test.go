package sshkey

import (
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/phemera-dev/phemera/internal/secret"
)

func TestCheckPrivateKeyAcceptsAKeyWithoutAPassphrase(t *testing.T) {
	t.Parallel()

	// arrange
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)

	block, err := ssh.MarshalPrivateKey(key, "")
	require.NoError(t, err)

	// act
	err = CheckPrivateKey(secret.NewBytes(pem.EncodeToMemory(block)))

	// assert
	assert.NoError(t, err)
}

func TestCheckPrivateKeyRefusesWhatIsNoPrivateKey(t *testing.T) {
	t.Parallel()

	for description, privateKey := range map[string]string{
		"nothing":      "",
		"a text":       "not a private key",
		"a public key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGVtcHR5",
		"a PEM block of another type": string(pem.EncodeToMemory(&pem.Block{
			Type:  "CERTIFICATE",
			Bytes: []byte("not a certificate"),
		})),
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := CheckPrivateKey(secret.NewBytes([]byte(privateKey)))

			// assert
			assert.ErrorIs(t, err, ErrPrivateKeyInvalid)
		})
	}
}

func TestCheckPrivateKeyRefusesAPrivateKeyThatSSHCanNotLogInWith(t *testing.T) {
	t.Parallel()

	// arrange
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)

	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	privateKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})

	// act
	err = CheckPrivateKey(secret.NewBytes(privateKey))

	// assert
	assert.ErrorIs(t, err, ErrPrivateKeyInvalid)
}

func TestCheckPrivateKeyRefusesAnEncryptedPEMBlock(t *testing.T) {
	t.Parallel()

	// arrange
	privateKey := pem.EncodeToMemory(&pem.Block{
		Type:    "RSA PRIVATE KEY",
		Headers: map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "AES-128-CBC,00000000000000000000000000000000"},
		Bytes:   []byte("the encrypted key"),
	})

	// act
	err := CheckPrivateKey(secret.NewBytes(privateKey))

	// assert
	assert.ErrorIs(t, err, ErrPrivateKeyEncrypted)
}

func TestCheckPrivateKeyRefusesAnOpenSSHKeyWithAPassphrase(t *testing.T) {
	t.Parallel()

	_, ed25519Key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)

	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	for description, key := range map[string]crypto.PrivateKey{
		"ed25519": ed25519Key,
		"ecdsa":   ecdsaKey,
		"rsa":     rsaKey,
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// arrange
			block, err := ssh.MarshalPrivateKeyWithPassphrase(key, "", []byte("a passphrase"))
			require.NoError(t, err)
			// ssh-keygen writes keys in this format. An encrypted PEM block
			// of the older format is a different case.
			require.Equal(t, "OPENSSH PRIVATE KEY", block.Type)

			// act
			err = CheckPrivateKey(secret.NewBytes(pem.EncodeToMemory(block)))

			// assert
			assert.ErrorIs(t, err, ErrPrivateKeyEncrypted)
		})
	}
}

func TestCheckHostKeyAcceptsAPublicKey(t *testing.T) {
	t.Parallel()

	// act
	err := CheckHostKey("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0")

	// assert
	assert.NoError(t, err)
}

func TestCheckHostKeyRefusesWhatIsNoPublicKey(t *testing.T) {
	t.Parallel()

	for description, hostKey := range map[string]string{
		"base64 that holds no key": "ssh-ed25519 AAAA",
		"a key that is cut off":    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGVtcHR5",
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := CheckHostKey(hostKey)

			// assert
			assert.ErrorIs(t, err, ErrHostKeyInvalid)
		})
	}
}

const devHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

func TestSameHostKeyMatchesTheSameKey(t *testing.T) {
	t.Parallel()

	for description, other := range map[string]string{
		"the same text":   devHostKey,
		"with a comment":  devHostKey + " root@host",
		"with a new line": devHostKey + "\n",
		"with whitespace": "\r\n\t" + devHostKey + " root@host \r\n",
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			same := SameHostKey(devHostKey, other)

			// assert
			assert.True(t, same)
		})
	}
}

func TestSameHostKeyTellsKeysApart(t *testing.T) {
	t.Parallel()

	for description, other := range map[string]string{
		"another key":      newHostKey(t),
		"no key":           "",
		"not a public key": "ssh-ed25519 AAAA",
		"two key lines":    devHostKey + "\n" + devHostKey,
		"comment line":     "# comment\r\n" + devHostKey,
		"embedded CR":      devHostKey + " comment\rmore",
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			same := SameHostKey(devHostKey, other)
			reversed := SameHostKey(other, devHostKey)

			// assert
			assert.False(t, same)
			assert.False(t, reversed)
		})
	}
}

func TestSameHostKeyMatchesNoValueThatIsNoKey(t *testing.T) {
	t.Parallel()

	// act
	same := SameHostKey("ssh-ed25519 AAAA", "ssh-ed25519 AAAA")

	// assert
	assert.False(t, same)
}

func newHostKey(t *testing.T) string {
	t.Helper()

	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	key, err := ssh.NewPublicKey(public)
	require.NoError(t, err)

	return string(ssh.MarshalAuthorizedKey(key))
}
