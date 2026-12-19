// ============================================================
// File      : cipher.go
// Proyek    : ContentHub (apps/api-go/internal/secrets)
// Deskripsi : Enkripsi AES-256-GCM untuk token akun sosial media menggunakan
//             stdlib Go dengan kunci 32 byte (base64) dari TOKEN_ENCRYPTION_KEY.
//             Perilaku fail-closed bila kunci kosong atau tidak valid.
// ============================================================

package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"strings"
)

const (
	EnvTokenEncryptionKey = "TOKEN_ENCRYPTION_KEY"
	KeySizeBytes          = 32
	NonceSizeBytes        = 12
)

var (
	ErrNotConfigured = errors.New("Fitur akun sosial media belum siap: TOKEN_ENCRYPTION_KEY harus diisi dengan kunci base64 tepat 32 byte.")
	ErrDecryptFailed = errors.New("Gagal mendekripsi token akun sosial media.")
)

type Cipher interface {
	EnsureConfigured() error
	Encrypt(plaintext string) (ciphertext []byte, nonce []byte, err error)
	Decrypt(ciphertext []byte, nonce []byte) (string, error)
}

type Options struct {
	Getenv func(string) string
}

type AESGCMCipher struct {
	getenv func(string) string
}

func NewCipher(opts Options) *AESGCMCipher {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	return &AESGCMCipher{getenv: getenv}
}

func (c *AESGCMCipher) loadAEAD() (cipher.AEAD, error) {
	raw := strings.TrimSpace(c.getenv(EnvTokenEncryptionKey))
	if raw == "" {
		return nil, ErrNotConfigured
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != KeySizeBytes {
		return nil, ErrNotConfigured
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrNotConfigured
	}
	aead, err := cipher.NewGCM(block)
	if err != nil || aead.NonceSize() != NonceSizeBytes {
		return nil, ErrNotConfigured
	}
	return aead, nil
}

func (c *AESGCMCipher) EnsureConfigured() error {
	_, err := c.loadAEAD()
	return err
}

func (c *AESGCMCipher) Encrypt(plaintext string) ([]byte, []byte, error) {
	aead, err := c.loadAEAD()
	if err != nil {
		return nil, nil, err
	}
	nonce := make([]byte, NonceSizeBytes)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, errors.New("gagal membuat nonce acak untuk enkripsi token")
	}
	ciphertext := aead.Seal(nil, nonce, []byte(plaintext), nil)
	return ciphertext, nonce, nil
}

func (c *AESGCMCipher) Decrypt(ciphertext []byte, nonce []byte) (string, error) {
	aead, err := c.loadAEAD()
	if err != nil {
		return "", err
	}
	if len(ciphertext) == 0 || len(nonce) != NonceSizeBytes {
		return "", ErrDecryptFailed
	}
	plaintext, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", ErrDecryptFailed
	}
	return string(plaintext), nil
}
