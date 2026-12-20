package secrets_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/services/secrets"
)

func TestVaultMLKEM1024RoundTripAndPersistence(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")
	v1 := secrets.NewVault("", keyPath)

	plain := "-----BEGIN OPENSSH PRIVATE KEY-----\nsuper-secret-key-material\n-----END OPENSSH PRIVATE KEY-----\n"
	ct1, err := v1.EncryptString(plain)
	if err != nil {
		t.Fatalf("EncryptString failed: %v", err)
	}
	ct2, err := v1.EncryptString(plain)
	if err != nil {
		t.Fatalf("second EncryptString failed: %v", err)
	}
	if !secrets.IsEncrypted(ct1) {
		t.Fatalf("expected pqv1 prefix, got %q", ct1[:10])
	}
	if ct1 == ct2 {
		t.Fatalf("expected unique ciphertexts per ML-KEM encapsulation")
	}

	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("expected key file persisted at %s: %v", keyPath, err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected key file mode 0600, got %o", perm)
	}

	// Reload from disk in a fresh Vault instance (simulating container restart).
	v2 := secrets.NewVault("", keyPath)
	got, err := v2.DecryptString(ct1)
	if err != nil {
		t.Fatalf("DecryptString after reload failed: %v", err)
	}
	if got != plain {
		t.Fatalf("decrypted mismatch: got %q, want %q", got, plain)
	}

	// Tampered ciphertext must fail authentication.
	parts := strings.Split(ct1, ":")
	parts[len(parts)-1] = "AAAA" + parts[len(parts)-1][4:]
	if _, err := v2.DecryptString(strings.Join(parts, ":")); err == nil {
		t.Fatalf("expected tampered ciphertext to fail decryption")
	}

	// JSON helper round-trip.
	type creds struct {
		AccessKey string `json:"access_key"`
		SecretKey string `json:"secret_key"`
	}
	encJSON, err := v2.EncryptJSON(creds{AccessKey: "AKIA123", SecretKey: "secret-456"})
	if err != nil {
		t.Fatalf("EncryptJSON failed: %v", err)
	}
	var decoded creds
	if err := v2.DecryptJSON(encJSON, &decoded); err != nil {
		t.Fatalf("DecryptJSON failed: %v", err)
	}
	if decoded.AccessKey != "AKIA123" || decoded.SecretKey != "secret-456" {
		t.Fatalf("unexpected decoded JSON: %+v", decoded)
	}
}
