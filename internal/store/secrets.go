package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/amiinnoriizade-lang/luxury-panell/internal/secure"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SecretRepository persists only authenticated ciphertext. The master key
// remains outside PostgreSQL and must be backed up independently.
type SecretRepository struct {
	pool  *pgxpool.Pool
	vault *secure.Vault
}

func NewSecretRepository(pool *pgxpool.Pool, vault *secure.Vault) (*SecretRepository, error) {
	if pool == nil || vault == nil {
		return nil, fmt.Errorf("database pool and secret vault are required")
	}
	return &SecretRepository{pool: pool, vault: vault}, nil
}

func secretAssociatedData(resourceType, resourceID, fieldName string) []byte {
	return []byte(resourceType + "\x00" + resourceID + "\x00" + fieldName)
}

func validSecretIdentity(resourceType, resourceID, fieldName string) bool {
	for _, value := range []string{resourceType, resourceID, fieldName} {
		if strings.TrimSpace(value) == "" || len(value) > 255 || strings.ContainsAny(value, "\x00\r\n") {
			return false
		}
	}
	return true
}

func (r *SecretRepository) Put(ctx context.Context, ownerAdminID *string, resourceType, resourceID, fieldName string, plaintext []byte) error {
	if !validSecretIdentity(resourceType, resourceID, fieldName) {
		return fmt.Errorf("invalid secret resource identity")
	}
	nonce, ciphertext, err := r.vault.Encrypt(plaintext, secretAssociatedData(resourceType, resourceID, fieldName))
	if err != nil {
		return err
	}
	id, err := secretUUID()
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO encrypted_secrets
		(id, owner_admin_id, resource_type, resource_id, field_name, key_version, nonce, ciphertext)
		VALUES($1,$2,$3,$4,$5,1,$6,$7)
		ON CONFLICT(resource_type, resource_id, field_name) DO UPDATE SET
			owner_admin_id=EXCLUDED.owner_admin_id,
			key_version=EXCLUDED.key_version,
			nonce=EXCLUDED.nonce,
			ciphertext=EXCLUDED.ciphertext,
			updated_at=now()`,
		id, ownerAdminID, resourceType, resourceID, fieldName, nonce, ciphertext)
	if err != nil {
		return fmt.Errorf("store encrypted secret: %w", err)
	}
	return nil
}

func (r *SecretRepository) Get(ctx context.Context, resourceType, resourceID, fieldName string) ([]byte, error) {
	if !validSecretIdentity(resourceType, resourceID, fieldName) {
		return nil, fmt.Errorf("invalid secret resource identity")
	}
	var keyVersion int16
	var nonce, ciphertext []byte
	err := r.pool.QueryRow(ctx, `SELECT key_version, nonce, ciphertext FROM encrypted_secrets
		WHERE resource_type=$1 AND resource_id=$2 AND field_name=$3`,
		resourceType, resourceID, fieldName).Scan(&keyVersion, &nonce, &ciphertext)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("secret not found")
		}
		return nil, fmt.Errorf("read encrypted secret: %w", err)
	}
	if keyVersion != 1 {
		return nil, fmt.Errorf("unsupported secret key version %d", keyVersion)
	}
	plaintext, err := r.vault.Decrypt(nonce, ciphertext, secretAssociatedData(resourceType, resourceID, fieldName))
	if err != nil {
		return nil, err
	}
	return plaintext, nil
}

func (r *SecretRepository) Delete(ctx context.Context, resourceType, resourceID, fieldName string) (bool, error) {
	if !validSecretIdentity(resourceType, resourceID, fieldName) {
		return false, fmt.Errorf("invalid secret resource identity")
	}
	tag, err := r.pool.Exec(ctx, `DELETE FROM encrypted_secrets
		WHERE resource_type=$1 AND resource_id=$2 AND field_name=$3`,
		resourceType, resourceID, fieldName)
	if err != nil {
		return false, fmt.Errorf("delete encrypted secret: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func secretUUID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate secret identifier: %w", err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(raw)
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}
