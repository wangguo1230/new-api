package common

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
)

// SecretBoxPrefix marks a value written by EncryptSecretBox. A stored value
// without the prefix is a legacy plaintext value and DecryptSecretBox returns
// it unchanged.
const SecretBoxPrefix = "enc:v1:"

// SecretBoxKeyEnv holds the base64 encoded 32-byte master key.
const SecretBoxKeyEnv = "UPSTREAM_RATE_CREDENTIAL_KEY"

var (
	// ErrSecretBoxKeyUnavailable means the master key is missing or is not 32
	// bytes. Callers must fail instead of storing or reading plaintext.
	ErrSecretBoxKeyUnavailable = errors.New("secret box master key is missing or invalid")
	// ErrSecretBoxDecryptFailed means the stored value belongs to another key
	// or to another scope, so it cannot be opened here.
	ErrSecretBoxDecryptFailed = errors.New("secret box value cannot be decrypted")
)

// secretBoxDecryptLogged keeps one log line per scope: a key that no longer
// matches would otherwise log on every read.
var secretBoxDecryptLogged sync.Map

func secretBoxKey() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv(SecretBoxKeyEnv))
	if raw == "" {
		return nil, ErrSecretBoxKeyUnavailable
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != 32 {
		return nil, ErrSecretBoxKeyUnavailable
	}
	return key, nil
}

// SecretBoxKeyAvailable reports whether a master key is usable.
func SecretBoxKeyAvailable() bool {
	_, err := secretBoxKey()
	return err == nil
}

// EncryptSecretBox seals plaintext with AES-256-GCM and binds it to aad, so a
// value copied to another scope cannot be opened there. It never falls back to
// plaintext: without a master key it fails.
func EncryptSecretBox(aad string, plaintext string) (string, error) {
	key, err := secretBoxKey()
	if err != nil {
		return "", err
	}
	gcm, err := secretBoxGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), []byte(aad))
	return SecretBoxPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptSecretBox opens a value written by EncryptSecretBox for the same aad.
// A value without the prefix is a legacy plaintext value and is returned as is.
func DecryptSecretBox(aad string, stored string) (string, error) {
	encoded, prefixed := strings.CutPrefix(stored, SecretBoxPrefix)
	if !prefixed {
		return stored, nil
	}
	key, err := secretBoxKey()
	if err != nil {
		return "", err
	}
	gcm, err := secretBoxGCM(key)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) <= gcm.NonceSize() {
		return "", secretBoxDecryptError(aad)
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(aad))
	if err != nil {
		return "", secretBoxDecryptError(aad)
	}
	return string(plaintext), nil
}

func secretBoxGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func secretBoxDecryptError(aad string) error {
	if _, logged := secretBoxDecryptLogged.LoadOrStore(aad, struct{}{}); !logged {
		SysError(LogText("secret box value cannot be decrypted with the configured key: scope=%s", aad))
	}
	return ErrSecretBoxDecryptFailed
}
