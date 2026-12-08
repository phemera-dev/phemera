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

const devHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBXe7le0QyMyXW1xMO1Sd7lgeKsvxe/ZFGc8Cp6+7DW0"

func TestHostKeyAcceptsASinglePublicKey(t *testing.T) {
	t.Parallel()

	for description, hostKey := range map[string]string{
		"the same text":   devHostKey,
		"with a comment":  devHostKey + " root@host",
		"with a new line": devHostKey + "\n",
		"with whitespace": "\r\n\t" + devHostKey + " root@host \r\n",
		"tab separator":   "ssh-ed25519\t" + devHostKey[len("ssh-ed25519 "):],
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			assert.NoError(t, CheckHostKey(hostKey))
			assert.True(t, SameHostKey(devHostKey, hostKey))
			assert.True(t, SameHostKey(hostKey, devHostKey))
		})
	}
}

func TestHostKeyRefusesInvalidOrAmbiguousValues(t *testing.T) {
	t.Parallel()

	for description, hostKey := range map[string]string{
		"no key":                   "",
		"base64 that holds no key": "ssh-ed25519 AAAA",
		"a key that is cut off":    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGVtcHR5",
		"two key lines":            devHostKey + "\n" + devHostKey,
		"comment line before key":  "# comment\r\n" + devHostKey,
		"comment line after key":   devHostKey + "\n# comment",
		"embedded CR":              devHostKey + " comment\rmore",
		"authorized keys options":  "no-port-forwarding " + devHostKey,
		"incorrect key type":       "ssh-rsa " + devHostKey[len("ssh-ed25519 "):],
	} {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			assert.ErrorIs(t, CheckHostKey(hostKey), ErrHostKeyInvalid)
			assert.False(t, SameHostKey(devHostKey, hostKey))
			assert.False(t, SameHostKey(hostKey, devHostKey))
			assert.False(t, SameHostKey(hostKey, hostKey))
		})
	}
}

func TestSameHostKeyTellsKeysApart(t *testing.T) {
	t.Parallel()

	other := newHostKey(t)
	require.NoError(t, CheckHostKey(other))
	assert.False(t, SameHostKey(devHostKey, other))
	assert.False(t, SameHostKey(other, devHostKey))
}

func newHostKey(t *testing.T) string {
	t.Helper()

	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	key, err := ssh.NewPublicKey(public)
	require.NoError(t, err)

	return string(ssh.MarshalAuthorizedKey(key))
}
