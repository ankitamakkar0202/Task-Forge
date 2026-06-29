package task

import (
	"fmt"

	"github.com/ankitamakkar0202/TaskForge/internal/task/secret"
)

type vaultSecretTask struct {
	provider secret.SecretProvider
	path     string
	keys     []string
}

func NewVaultSecretTask(config map[string]any) (Handler, error) {
	providerType, _ := config["provider"].(string)
	if providerType == "" {
		return nil, fmt.Errorf("vault_secret task requires 'provider' in config")
	}

	path, _ := config["secret_path"].(string)
	if path == "" {
		return nil, fmt.Errorf("vault_secret task requires 'secret_path' in config")
	}

	var keys []string
	if raw, ok := config["keys"].([]any); ok {
		for _, k := range raw {
			keys = append(keys, fmt.Sprintf("%v", k))
		}
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("vault_secret task requires at least one key in 'keys'")
	}

	provider, err := secret.NewProvider(providerType, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create secret provider: %w", err)
	}

	return &vaultSecretTask{provider: provider, path: path, keys: keys}, nil
}

func (t *vaultSecretTask) Execute(ctx TaskContext) TaskResult {
	secrets, err := t.provider.GetSecret(ctx.Ctx, t.path, t.keys)
	if err != nil {
		return TaskResult{Error: fmt.Errorf("failed to retrieve secrets: %w", err)}
	}

	// Wrap every value in SecretString — they serialize as ***REDACTED*** in all outputs
	output := make(map[string]any, len(secrets))
	for k, v := range secrets {
		output[k] = NewSecretString(v)
	}

	return TaskResult{Output: output}
}
