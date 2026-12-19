// ============================================================
// File      : cipher_test.go
// Proyek    : ContentHub (apps/api-go/internal/secrets)
// Deskripsi : Unit test enkripsi AES-256-GCM (round-trip, nonce unik,
//             fail-closed env tidak valid, kunci salah, & data rusak).
// ============================================================

package secrets_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/contenthub/monorepo/apps/api-go/internal/secrets"
)

func generateTestKeyB64(t *testing.T, length int) string {
	t.Helper()
	buf := make([]byte, length)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func envWithKey(keyB64 string) func(string) string {
	return func(name string) string {
		if name == secrets.EnvTokenEncryptionKey {
			return keyB64
		}
		return ""
	}
}

func TestAESGCMRoundTripAndUniqueNonces(t *testing.T) {
	key := generateTestKeyB64(t, 32)
	c := secrets.NewCipher(secrets.Options{Getenv: envWithKey(key)})

	if err := c.EnsureConfigured(); err != nil {
		t.Fatalf("expected configured cipher, got %v", err)
	}

	const sample = "dummy-access-token-value"
	ct1, nonce1, err := c.Encrypt(sample)
	if err != nil {
		t.Fatalf("Encrypt #1 failed: %v", err)
	}
	ct2, nonce2, err := c.Encrypt(sample)
	if err != nil {
		t.Fatalf("Encrypt #2 failed: %v", err)
	}

	if len(nonce1) != secrets.NonceSizeBytes || len(nonce2) != secrets.NonceSizeBytes {
		t.Fatalf("expected 12-byte nonces, got %d and %d", len(nonce1), len(nonce2))
	}
	if bytes.Equal(nonce1, nonce2) {
		t.Fatalf("expected unique random nonces per encryption")
	}
	if bytes.Equal(ct1, ct2) {
		t.Fatalf("expected distinct ciphertexts for identical plaintexts")
	}
	if bytes.Contains(ct1, []byte(sample)) {
		t.Fatalf("ciphertext must not contain plaintext")
	}

	got1, err := c.Decrypt(ct1, nonce1)
	if err != nil || got1 != sample {
		t.Fatalf("Decrypt #1 mismatch: got=%q err=%v", got1, err)
	}
	got2, err := c.Decrypt(ct2, nonce2)
	if err != nil || got2 != sample {
		t.Fatalf("Decrypt #2 mismatch: got=%q err=%v", got2, err)
	}
}

func TestAESGCMFailClosedOnInvalidKeys(t *testing.T) {
	cases := []struct {
		name string
		key  string
	}{
		{name: "empty", key: ""},
		{name: "whitespace", key: "   "},
		{name: "invalid base64", key: "not-valid-base64!!!"},
		{name: "16 bytes", key: generateTestKeyB64(t, 16)},
		{name: "31 bytes", key: generateTestKeyB64(t, 31)},
		{name: "33 bytes", key: generateTestKeyB64(t, 33)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := secrets.NewCipher(secrets.Options{Getenv: envWithKey(tc.key)})
			if err := c.EnsureConfigured(); !errors.Is(err, secrets.ErrNotConfigured) {
				t.Fatalf("expected ErrNotConfigured, got %v", err)
			}
			if _, _, err := c.Encrypt("secret"); !errors.Is(err, secrets.ErrNotConfigured) {
				t.Fatalf("expected ErrNotConfigured from Encrypt, got %v", err)
			}
			if _, err := c.Decrypt([]byte("abc"), make([]byte, secrets.NonceSizeBytes)); !errors.Is(err, secrets.ErrNotConfigured) {
				t.Fatalf("expected ErrNotConfigured from Decrypt, got %v", err)
			}
		})
	}
}

func TestAESGCMDecryptRejectsWrongKeyAndCorruptedData(t *testing.T) {
	key1 := generateTestKeyB64(t, 32)
	key2 := generateTestKeyB64(t, 32)

	c1 := secrets.NewCipher(secrets.Options{Getenv: envWithKey(key1)})
	c2 := secrets.NewCipher(secrets.Options{Getenv: envWithKey(key2)})

	ct, nonce, err := c1.Encrypt("sensitive-token")
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Wrong key
	if _, err := c2.Decrypt(ct, nonce); !errors.Is(err, secrets.ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed with wrong key, got %v", err)
	}

	// Corrupted ciphertext
	corrupted := append([]byte(nil), ct...)
	corrupted[0] ^= 0xFF
	if _, err := c1.Decrypt(corrupted, nonce); !errors.Is(err, secrets.ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed with corrupted ciphertext, got %v", err)
	}

	// Wrong nonce length
	if _, err := c1.Decrypt(ct, nonce[:8]); !errors.Is(err, secrets.ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed with short nonce, got %v", err)
	}

	// Empty ciphertext
	if _, err := c1.Decrypt(nil, nonce); !errors.Is(err, secrets.ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed with empty ciphertext, got %v", err)
	}
}
