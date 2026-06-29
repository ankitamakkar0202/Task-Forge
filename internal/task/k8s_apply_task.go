package task

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// k8sApplyTask applies a Kubernetes manifest via kubectl.
// Container sandboxing and direct API server integration are v2 concerns.
type k8sApplyTask struct {
	manifest   string
	namespace  string
	kubeconfig string
}

func NewK8sApplyTask(config map[string]any) (Handler, error) {
	manifest, _ := config["manifest"].(string)
	if manifest == "" {
		return nil, fmt.Errorf("k8s_apply task requires 'manifest' in config")
	}
	ns, _ := config["namespace"].(string)
	if ns == "" {
		ns = "default"
	}
	kc, _ := config["kubeconfig"].(string)
	return &k8sApplyTask{manifest: manifest, namespace: ns, kubeconfig: kc}, nil
}

func (t *k8sApplyTask) Execute(ctx TaskContext) TaskResult {
	args := []string{"apply", "-f", "-", "-n", t.namespace}
	if t.kubeconfig != "" {
		args = append([]string{"--kubeconfig", t.kubeconfig}, args...)
	}

	cmd := exec.CommandContext(ctx.Ctx, "kubectl", args...)
	cmd.Stdin = strings.NewReader(t.manifest)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return TaskResult{
			Error: fmt.Errorf("kubectl apply failed: %w\nstderr: %s", err, stderr.String()),
		}
	}

	return TaskResult{
		Output: map[string]any{
			"namespace":      t.namespace,
			"applied":        true,
			"kubectl_output": stdout.String(),
		},
	}
}
