package secret

import (
	"context"
	"fmt"
)

// SecretProvider is the extensibility seam for secret backends.
// Adding a new backend (GCP Secret Manager, Azure Key Vault) requires
// only a new file implementing this interface.
type SecretProvider interface {
	GetSecret(ctx context.Context, path string, keys []string) (map[string]string, error)
}

func NewProvider(providerType string, config map[string]any) (SecretProvider, error) {
	switch providerType {
	case "hashicorp_vault":
		return newVaultProvider(config)
	case "aws_secrets_manager":
		return newAWSSecretsManagerProvider(config)
	default:
		return nil, fmt.Errorf("unknown secret provider: %s", providerType)
	}
}
