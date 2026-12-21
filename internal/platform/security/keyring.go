package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// Keyring performs AES-256-GCM envelope encryption with key rotation. Ciphertexts look like "<keyID>:<base64(nonce|ct)>"
// so old ciphertexts stay readable after the active key changes. The additional data (aad) binds a ciphertext to its
// owner, e.g. "user:<id>:totp", so a value copied to another row fails to decrypt.
type Keyring struct {
	active string
	aeads  map[string]cipher.AEAD
}

// ErrDecrypt is returned for any malformed, tampered or unknown-key ciphertext.
var ErrDecrypt = errors.New("security: cannot decrypt value")

// NewKeyring builds a keyring from 32-byte keys; active must be one of them.
func NewKeyring(keys map[string][]byte, active string) (*Keyring, error) {
	k := &Keyring{active: active, aeads: make(map[string]cipher.AEAD, len(keys))}
	for id, key := range keys {
		if len(key) != 32 {
			return nil, fmt.Errorf("security: key %q must be 32 bytes", id)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		k.aeads[id] = aead
	}
	if _, ok := k.aeads[active]; !ok {
		return nil, fmt.Errorf("security: active key %q not in keyring", active)
	}
	return k, nil
}

// Encrypt seals plaintext with the active key.
func (k *Keyring) Encrypt(plaintext []byte, aad string) (string, error) {
	aead := k.aeads[k.active]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nonce, nonce, plaintext, []byte(aad))
	return k.active + ":" + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// Decrypt opens a ciphertext produced by Encrypt with any key still in the ring.
func (k *Keyring) Decrypt(ciphertext, aad string) ([]byte, error) {
	id, b64, ok := strings.Cut(ciphertext, ":")
	aead, known := k.aeads[id]
	if !ok || !known {
		return nil, ErrDecrypt
	}
	raw, err := base64.RawStdEncoding.DecodeString(b64)
	if err != nil || len(raw) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrDecrypt
	}
	pt, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], []byte(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

// NeedsRotation reports whether a ciphertext was sealed with a key other than the active one.
func (k *Keyring) NeedsRotation(ciphertext string) bool {
	id, _, _ := strings.Cut(ciphertext, ":")
	return id != k.active
}
