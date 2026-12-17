package secure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
)

// Vault encrypts application secrets with AES-256-GCM.
type Vault struct {
	aead cipher.AEAD
}

func NewVault(key []byte) (*Vault, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("AES-256-GCM key must be exactly 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}
	return &Vault{aead: aead}, nil
}

func NewVaultFromHex(encoded string) (*Vault, error) {
	key, err := hex.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("decode master key: %w", err)
	}
	return NewVault(key)
}

func (v *Vault) Encrypt(plaintext, associatedData []byte) (nonce, ciphertext []byte, err error) {
	if v == nil || v.aead == nil {
		return nil, nil, fmt.Errorf("secret vault is not initialized")
	}
	nonce = make([]byte, v.aead.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, fmt.Errorf("generate secret nonce: %w", err)
	}
	ciphertext = v.aead.Seal(nil, nonce, plaintext, associatedData)
	return nonce, ciphertext, nil
}

func (v *Vault) Decrypt(nonce, ciphertext, associatedData []byte) ([]byte, error) {
	if v == nil || v.aead == nil {
		return nil, fmt.Errorf("secret vault is not initialized")
	}
	if len(nonce) != v.aead.NonceSize() || len(ciphertext) < v.aead.Overhead() {
		return nil, fmt.Errorf("invalid encrypted secret format")
	}
	plaintext, err := v.aead.Open(nil, nonce, ciphertext, associatedData)
	if err != nil {
		return nil, fmt.Errorf("decrypt secret: authentication failed")
	}
	return plaintext, nil
}
