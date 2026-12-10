package db

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestProfileSecretEnvelope(t *testing.T) {
	const secret = "test-model-credential-not-real"
	t.Setenv(profileSecretEnv, "")
	plain, encrypted, err := encodeProfileSecret(secret)
	if err != nil || plain != secret || encrypted != "" {
		t.Fatal("legacy mode did not preserve the plaintext representation")
	}
	t.Setenv(profileSecretEnv, strings.Repeat("01", 32))
	plain, encrypted, err = encodeProfileSecret(secret)
	if err != nil || plain != "" || !strings.HasPrefix(encrypted, profileSecretPrefix) || strings.Contains(encrypted, secret) {
		t.Fatal("expected only an encrypted representation")
	}
	_, second, err := encodeProfileSecret(secret)
	if err != nil || second == encrypted {
		t.Fatal("encryption did not use a fresh nonce")
	}
	got, err := decodeProfileSecret("", encrypted)
	if err != nil || got != secret {
		t.Fatal("encrypted key did not round-trip")
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encrypted, profileSecretPrefix))
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	corrupt := profileSecretPrefix + base64.RawStdEncoding.EncodeToString(data)
	if got, err := decodeProfileSecret(secret, corrupt); got != "" || !errors.Is(err, errProfileSecretUnavailable) {
		t.Fatal("damaged ciphertext was accepted or fell back to plaintext")
	}
	for _, value := range []string{"", strings.Repeat("02", 32)} {
		t.Setenv(profileSecretEnv, value)
		if got, err := decodeProfileSecret("", encrypted); got != "" || !errors.Is(err, errProfileSecretUnavailable) {
			t.Fatal("missing/wrong encryption key was accepted")
		}
		if got, err := decodeProfileSecret(secret, ""); got != secret || err != nil {
			t.Fatal("legacy plaintext stopped working")
		}
	}
	t.Setenv(profileSecretEnv, "invalid")
	if _, _, err := encodeProfileSecret(secret); !errors.Is(err, errProfileSecretConfig) {
		t.Fatal("invalid configuration silently downgraded")
	}
}
