// ============================================================
// File      : vault.go
// Proyek    : ContentHub
// Deskripsi : Deep module AES-256-GCM TokenVault untuk enkripsi token OAuth multi-akun
// Dibuat    : scaffoldev v0.2.0, 2026-12-16
// ============================================================

package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

const aes256KeyBytes = 32

// TokenVault menyembunyikan kompleksitas pembangkitan nonce, autentikasi tag GCM,
// dan serialisasi Base64 di balik dua operasi sederhana: Seal dan Open.
type TokenVault struct {
	aead cipher.AEAD
}

// NewTokenVaultFromHex memvalidasi kunci hex 32-byte dan membangun cipher AES-256-GCM.
func NewTokenVaultFromHex(hexKey string) (*TokenVault, error) {
	rawKey, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, fmt.Errorf("crypto.NewTokenVaultFromHex decode hex: %w", err)
	}
	if len(rawKey) != aes256KeyBytes {
		return nil, fmt.Errorf("crypto.NewTokenVaultFromHex invalid key length: got %d bytes, want %d", len(rawKey), aes256KeyBytes)
	}

	block, err := aes.NewCipher(rawKey)
	if err != nil {
		return nil, fmt.Errorf("crypto.NewTokenVaultFromHex init aes: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto.NewTokenVaultFromHex init gcm: %w", err)
	}

	return &TokenVault{aead: aead}, nil
}

// Seal mengenkripsi plaintext token menjadi format base64(nonce || ciphertext || tag).
func (v *TokenVault) Seal(plaintext string) (string, error) {
	if plaintext == "" {
		return "", errors.New("crypto.TokenVault.Seal: plaintext token must not be empty")
	}

	nonce := make([]byte, v.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("crypto.TokenVault.Seal read nonce: %w", err)
	}

	sealed := v.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Open mendekripsi payload base64(nonce || ciphertext || tag) kembali ke token asli.
func (v *TokenVault) Open(encodedCiphertext string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(encodedCiphertext)
	if err != nil {
		return "", fmt.Errorf("crypto.TokenVault.Open decode base64: %w", err)
	}

	nonceSize := v.aead.NonceSize()
	if len(raw) <= nonceSize {
		return "", errors.New("crypto.TokenVault.Open: ciphertext payload shorter than nonce")
	}

	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plaintext, err := v.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("crypto.TokenVault.Open decrypt gcm: %w", err)
	}

	return string(plaintext), nil
}
