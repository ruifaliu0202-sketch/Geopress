package leads

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"strings"
)

type Cipher struct {
	key []byte
}

func NewCipher(raw string) *Cipher {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return &Cipher{}
	}
	if decoded, err := hex.DecodeString(raw); err == nil && (len(decoded) == 16 || len(decoded) == 24 || len(decoded) == 32) {
		return &Cipher{key: decoded}
	}
	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && (len(decoded) == 16 || len(decoded) == 24 || len(decoded) == 32) {
		return &Cipher{key: decoded}
	}
	sum := sha256.Sum256([]byte(raw))
	return &Cipher{key: sum[:]}
}
func (c *Cipher) Available() bool {
	return c != nil && len(c.key) > 0
}
func (c *Cipher) Seal(value string) ([]byte, error) {
	if !c.Available() {
		return nil, ErrContactKeyRequired
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(value), nil), nil
}
func (c *Cipher) Open(value []byte) (string, error) {
	if !c.Available() {
		return "", ErrContactKeyRequired
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(value) < gcm.NonceSize() {
		return "", errors.New("invalid crm ciphertext")
	}
	plain, err := gcm.Open(nil, value[:gcm.NonceSize()], value[gcm.NonceSize():], nil)
	return string(plain), err
}
func HashValue(value string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return hex.EncodeToString(sum[:])
}
