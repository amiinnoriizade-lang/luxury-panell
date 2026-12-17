package secure

import (
	"bytes"
	"testing"
)

func TestVaultEncryptDecryptAndBindAssociatedData(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	vault, err := NewVault(key)
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("private-protocol-password")
	aad := []byte("protocol-instance:123:password")
	nonce, ciphertext, err := vault.Encrypt(plaintext, aad)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, plaintext) {
		t.Fatal("ciphertext contains plaintext")
	}
	got, err := vault.Decrypt(nonce, ciphertext, aad)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatal("decrypted value differs from original")
	}
	if _, err := vault.Decrypt(nonce, ciphertext, []byte("another-resource")); err == nil {
		t.Fatal("ciphertext was accepted with different associated data")
	}
	corrupted := append([]byte(nil), ciphertext...)
	corrupted[len(corrupted)-1] ^= 0x01
	if _, err := vault.Decrypt(nonce, corrupted, aad); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}

func TestVaultRejectsInvalidKeysAndNonce(t *testing.T) {
	if _, err := NewVault([]byte("short")); err == nil {
		t.Fatal("short AES key accepted")
	}
	vault, err := NewVault(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Decrypt([]byte("short"), []byte("ciphertext"), nil); err == nil {
		t.Fatal("invalid nonce accepted")
	}
}
