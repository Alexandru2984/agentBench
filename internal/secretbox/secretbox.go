// Package secretbox encrypts small secrets that the server must be able to read
// back, such as TOTP seeds and webhook addresses.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

const keyBytes = 32

var ErrUnavailable = errors.New("secret encryption is not configured")

type Box struct{ aead cipher.AEAD }

// New returns a nil Box for an empty key: features that need encryption report
// themselves as unavailable instead of storing secrets in the clear.
func New(encodedKey string) (*Box, error) {
	if encodedKey == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != keyBytes {
		return nil, errors.New("the encryption key must be 32 random bytes in base64")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

func (b *Box) Available() bool { return b != nil }

// Seal binds the ciphertext to its purpose and owner, so a row copied to another
// account or column does not decrypt.
func (b *Box) Seal(plaintext, binding string) ([]byte, error) {
	if b == nil {
		return nil, ErrUnavailable
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, []byte(plaintext), []byte(binding)), nil
}

func (b *Box) Open(ciphertext []byte, binding string) (string, error) {
	if b == nil {
		return "", ErrUnavailable
	}
	if len(ciphertext) < b.aead.NonceSize() {
		return "", errors.New("ciphertext is too short")
	}
	size := b.aead.NonceSize()
	plaintext, err := b.aead.Open(nil, ciphertext[:size], ciphertext[size:], []byte(binding))
	if err != nil {
		return "", errors.New("unable to decrypt the stored secret")
	}
	return string(plaintext), nil
}
