package secret

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

type vaultProvider struct {
	addr  string
	token string
}

func newVaultProvider(config map[string]any) (*vaultProvider, error) {
	addr, _ := config["vault_addr"].(string)
	if addr == "" {
		addr = "http://127.0.0.1:8200"
	}

	token := ""
	if envKey, ok := config["vault_token_env"].(string); ok && envKey != "" {
		token = os.Getenv(envKey)
	}
	if token == "" {
		token = os.Getenv("VAULT_TOKEN")
	}
	if token == "" {
		return nil, fmt.Errorf("vault token not found: set VAULT_TOKEN or vault_token_env in config")
	}

	return &vaultProvider{addr: addr, token: token}, nil
}

func (v *vaultProvider) GetSecret(ctx context.Context, path string, keys []string) (map[string]string, error) {
	url := fmt.Sprintf("%s/v1/%s", v.addr, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Vault-Token", v.token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("vault request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vault returned status %d for path %s", resp.StatusCode, path)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var payload struct {
		Data struct {
			Data map[string]string `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse vault response: %w", err)
	}

	result := make(map[string]string, len(keys))
	for _, k := range keys {
		v, ok := payload.Data.Data[k]
		if !ok {
			return nil, fmt.Errorf("key %q not found in vault secret at path %s", k, path)
		}
		result[k] = v
	}
	return result, nil
}
