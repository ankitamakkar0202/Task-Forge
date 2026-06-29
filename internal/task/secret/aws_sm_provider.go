package secret

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// awsSecretsManagerProvider retrieves secrets via the AWS CLI.
// Full AWS Signature V4 signing is a v2 concern; the CLI approach keeps
// the implementation dependency-free while remaining production-usable
// in environments where the AWS CLI is present (most CI/CD runners).
type awsSecretsManagerProvider struct {
	region string
}

func newAWSSecretsManagerProvider(config map[string]any) (*awsSecretsManagerProvider, error) {
	region, _ := config["region"].(string)
	if region == "" {
		region = "us-east-1"
	}
	return &awsSecretsManagerProvider{region: region}, nil
}

func (a *awsSecretsManagerProvider) GetSecret(ctx context.Context, path string, keys []string) (map[string]string, error) {
	cmd := exec.CommandContext(ctx,
		"aws", "secretsmanager", "get-secret-value",
		"--secret-id", path,
		"--region", a.region,
		"--query", "SecretString",
		"--output", "text",
	)

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("aws secretsmanager get-secret-value failed: %w", err)
	}

	raw := strings.TrimSpace(string(out))
	var allSecrets map[string]string
	if err := json.Unmarshal([]byte(raw), &allSecrets); err != nil {
		return nil, fmt.Errorf("failed to parse secret JSON from AWS SM: %w", err)
	}

	result := make(map[string]string, len(keys))
	for _, k := range keys {
		v, ok := allSecrets[k]
		if !ok {
			return nil, fmt.Errorf("key %q not found in secret %s", k, path)
		}
		result[k] = v
	}
	return result, nil
}
