package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha3"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	keyPrefix      = "mlkem1024-v1:"
	envelopePrefix = "pqv1:"
	hkdfInfo       = "mysql-dumper-go:pqv1:mlkem1024-sha3-512-aes256gcm"
	envelopeAAD    = "mysql-dumper-go:pqv1:mlkem1024-sha3-512-aes256gcm"
)

// Vault provides quantum-resistant encryption at rest using NIST FIPS 203
// ML-KEM-1024 key encapsulation paired with HKDF-SHA3-512 and AES-256-GCM.
//
// The 64-byte ML-KEM-1024 seed is persisted in a local key file (e.g. mounted
// via a Docker volume at SECRETS_KEY_PATH) with 0600 permissions.
type Vault struct {
	keyPath string

	mu sync.Mutex
	dk *mlkem.DecapsulationKey1024
}

// NewVault creates a Vault backed by keyPath. If keyPath is relative, it is
// resolved against basePath. The key file is loaded lazily (and generated with
// 0600 permissions if absent) on first Encrypt/Decrypt/EnsureKey call.
func NewVault(basePath, keyPath string) *Vault {
	p := strings.TrimSpace(keyPath)
	if p == "" {
		p = filepath.Join("storage", "app", "keys", "master.key")
	}
	if !filepath.IsAbs(p) && basePath != "" {
		p = filepath.Join(basePath, p)
	}
	return &Vault{keyPath: p}
}

func (v *Vault) KeyPath() string {
	return v.keyPath
}

// EnsureKey loads the local ML-KEM-1024 key file, generating and persisting a
// fresh key atomically if none exists yet.
func (v *Vault) EnsureKey() error {
	_, err := v.loadKey()
	return err
}

// GenerateKey writes a brand-new ML-KEM-1024 key to v.keyPath. When force is
// false, it returns an error if a key file already exists.
func (v *Vault) GenerateKey(force bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if !force {
		if _, err := os.Stat(v.keyPath); err == nil {
			return fmt.Errorf("secrets key already exists at %s (pass --force to overwrite)", v.keyPath)
		}
	}

	dk, err := mlkem.GenerateKey1024()
	if err != nil {
		return fmt.Errorf("generate ml-kem-1024 key: %w", err)
	}
	if err := writeKeyFile(v.keyPath, dk); err != nil {
		return err
	}
	v.dk = dk
	return nil
}

func (v *Vault) loadKey() (*mlkem.DecapsulationKey1024, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.dk != nil {
		return v.dk, nil
	}

	raw, err := os.ReadFile(v.keyPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			dk, genErr := mlkem.GenerateKey1024()
			if genErr != nil {
				return nil, fmt.Errorf("generate ml-kem-1024 key: %w", genErr)
			}
			if writeErr := writeKeyFile(v.keyPath, dk); writeErr != nil {
				return nil, writeErr
			}
			v.dk = dk
			return dk, nil
		}
		return nil, fmt.Errorf("read secrets key %s: %w", v.keyPath, err)
	}

	dk, err := parseKeyFile(string(raw))
	if err != nil {
		return nil, fmt.Errorf("parse secrets key %s: %w", v.keyPath, err)
	}
	v.dk = dk
	return dk, nil
}

func writeKeyFile(path string, dk *mlkem.DecapsulationKey1024) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create secrets key directory %s: %w", dir, err)
	}
	encoded := keyPrefix + base64.StdEncoding.EncodeToString(dk.Bytes()) + "\n"
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(encoded), 0o600); err != nil {
		return fmt.Errorf("write temporary secrets key: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("chmod secrets key: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("persist secrets key %s: %w", path, err)
	}
	return nil
}

func parseKeyFile(content string) (*mlkem.DecapsulationKey1024, error) {
	line := strings.TrimSpace(content)
	if !strings.HasPrefix(line, keyPrefix) {
		return nil, errors.New("unsupported key format (expected mlkem1024-v1)")
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, keyPrefix))
	if err != nil {
		return nil, fmt.Errorf("decode key base64: %w", err)
	}
	if len(seed) != mlkem.SeedSize {
		return nil, fmt.Errorf("invalid ML-KEM-1024 seed length: got %d, want %d", len(seed), mlkem.SeedSize)
	}
	return mlkem.NewDecapsulationKey1024(seed)
}

// IsEncrypted reports whether s carries a pqv1 envelope prefix.
func IsEncrypted(s string) bool {
	return strings.HasPrefix(s, envelopePrefix)
}

// EncryptString encrypts plaintext with a fresh ML-KEM-1024 encapsulation,
// HKDF-SHA3-512 key derivation, and AES-256-GCM authenticated encryption.
func (v *Vault) EncryptString(plaintext string) (string, error) {
	dk, err := v.loadKey()
	if err != nil {
		return "", err
	}

	sharedSecret, kemCiphertext := dk.EncapsulationKey().Encapsulate()

	aead, err := deriveAEAD(sharedSecret, kemCiphertext)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate gcm nonce: %w", err)
	}

	sealed := aead.Seal(nil, nonce, []byte(plaintext), []byte(envelopeAAD))
	return envelopePrefix +
		base64.StdEncoding.EncodeToString(kemCiphertext) + ":" +
		base64.StdEncoding.EncodeToString(nonce) + ":" +
		base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptString decrypts a pqv1 envelope produced by EncryptString.
func (v *Vault) DecryptString(encoded string) (string, error) {
	if !IsEncrypted(encoded) {
		return "", errors.New("secrets: ciphertext is missing pqv1 prefix")
	}
	parts := strings.Split(strings.TrimPrefix(encoded, envelopePrefix), ":")
	if len(parts) != 3 {
		return "", errors.New("secrets: malformed pqv1 envelope")
	}

	kemCiphertext, err := base64.StdEncoding.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("secrets: decode kem ciphertext: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("secrets: decode nonce: %w", err)
	}
	sealed, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("secrets: decode payload: %w", err)
	}

	dk, err := v.loadKey()
	if err != nil {
		return "", err
	}

	sharedSecret, err := dk.Decapsulate(kemCiphertext)
	if err != nil {
		return "", fmt.Errorf("secrets: ml-kem decapsulate: %w", err)
	}

	aead, err := deriveAEAD(sharedSecret, kemCiphertext)
	if err != nil {
		return "", err
	}
	if len(nonce) != aead.NonceSize() {
		return "", fmt.Errorf("secrets: invalid nonce size %d", len(nonce))
	}

	plain, err := aead.Open(nil, nonce, sealed, []byte(envelopeAAD))
	if err != nil {
		return "", fmt.Errorf("secrets: decrypt payload: %w", err)
	}
	return string(plain), nil
}

// EncryptJSON marshals value as JSON and encrypts it into a pqv1 envelope.
func (v *Vault) EncryptJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("secrets: marshal json: %w", err)
	}
	return v.EncryptString(string(raw))
}

// DecryptJSON decrypts a pqv1 envelope and unmarshals the JSON into dst.
func (v *Vault) DecryptJSON(encoded string, dst any) error {
	plain, err := v.DecryptString(encoded)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(plain), dst); err != nil {
		return fmt.Errorf("secrets: unmarshal json: %w", err)
	}
	return nil
}

func deriveAEAD(sharedSecret, kemCiphertext []byte) (cipher.AEAD, error) {
	salt := sha3.Sum256(kemCiphertext)
	symKey, err := hkdf.Key(sha3.New512, sharedSecret, salt[:], hkdfInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("secrets: hkdf-sha3-512 derive: %w", err)
	}
	block, err := aes.NewCipher(symKey)
	if err != nil {
		return nil, fmt.Errorf("secrets: aes-256 init: %w", err)
	}
	return cipher.NewGCM(block)
}
