package workos

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// IsNotFound reports whether err was caused by the Vault API answering 404,
// e.g. an object name that does not exist.
func IsNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "status: 404")
}

// Vault KV storage: WorkOS Vault encrypted objects, used to hold per-company
// secrets. Each object is envelope-encrypted by WorkOS and cryptographically
// isolated by its key context (the Kea organization), so no secret material
// is ever persisted in our own database.
// Reference: https://workos.com/docs/reference/vault/object

// VaultCreateKvParams is the payload for creating a Vault KV object.
type VaultCreateKvParams struct {
	// KeyContext determines the key-encrypting-key; must contain the
	// organization_id the data belongs to.
	KeyContext map[string]string `json:"key_context"`
	Name       string            `json:"name"`
	Value      string            `json:"value"`
}

// VaultObject is a stored Vault KV item. Value is plaintext here because the
// caller sits inside the trust boundary; WorkOS stores it encrypted.
type VaultObject struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Value     string `json:"value"`
	VersionID string `json:"version_id,omitempty"`
}

type vaultObjectResponse struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Value     string            `json:"value"`
	VersionID string            `json:"version_id"`
	Context   map[string]string `json:"context"`
}

func (r vaultObjectResponse) toObject() *VaultObject {
	return &VaultObject{
		ID:        r.ID,
		Name:      r.Name,
		Value:     r.Value,
		VersionID: r.VersionID,
	}
}

// CreateVaultKV encrypts and stores a new object.
func (c *Client) CreateVaultKV(ctx context.Context, params *VaultCreateKvParams) (*VaultObject, error) {
	var resp vaultObjectResponse
	if err := c.do(ctx, http.MethodPost, "/vault/v1/kv", params, &resp); err != nil {
		return nil, fmt.Errorf("vault create kv %s: %w", params.Name, err)
	}
	return resp.toObject(), nil
}

// ReadVaultKVByName fetches an object by its unique name.
func (c *Client) ReadVaultKVByName(ctx context.Context, name string) (*VaultObject, error) {
	var resp vaultObjectResponse
	if err := c.do(ctx, http.MethodGet, "/vault/v1/kv/name/"+name, nil, &resp); err != nil {
		return nil, fmt.Errorf("vault read kv %s: %w", name, err)
	}
	return resp.toObject(), nil
}

// UpdateVaultKV replaces an object's value. versionID, when non-empty, acts
// as an optimistic-consistency lock against concurrent writers.
func (c *Client) UpdateVaultKV(ctx context.Context, id, value, versionID string) (*VaultObject, error) {
	body := map[string]string{"value": value}
	if versionID != "" {
		body["version_id"] = versionID
	}
	var resp vaultObjectResponse
	if err := c.do(ctx, http.MethodPut, "/vault/v1/kv/"+id, body, &resp); err != nil {
		return nil, fmt.Errorf("vault update kv %s: %w", id, err)
	}
	return resp.toObject(), nil
}

// DeleteVaultKV permanently removes an object.
func (c *Client) DeleteVaultKV(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/vault/v1/kv/"+id, nil, nil)
}
