// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
)

// Box encrypts stored secrets with AES-256-GCM under a key file.
type Box struct{ gcm cipher.AEAD }

// OpenBox reads the key file, creating it on first use.
func OpenBox(path string) (*Box, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
		err = os.WriteFile(path, key, 0o600)
	}
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("the secret key file is damaged")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	return &Box{g}, err
}

// Seal encrypts b.
func (b *Box) Seal(plain []byte) []byte {
	nonce := make([]byte, b.gcm.NonceSize())
	_, _ = rand.Read(nonce)
	return b.gcm.Seal(nonce, nonce, plain, nil)
}

// Open decrypts what Seal returned.
func (b *Box) Open(sealed []byte) ([]byte, error) {
	n := b.gcm.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("damaged secret")
	}
	return b.gcm.Open(nil, sealed[:n], sealed[n:], nil)
}

// RandomToken returns 32 random bytes as text.
func RandomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken is how tokens are stored, so a stolen database holds no logins.
func HashToken(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}
