package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
)

type k8sProbe struct {
	namespace  string
	name       string
	kubeconfig string
}

func newK8sProbe(config map[string]any) (*k8sProbe, error) {
	name, _ := config["name"].(string)
	if name == "" {
		return nil, fmt.Errorf("k8s_deployment probe requires 'name' in config")
	}
	ns, _ := config["namespace"].(string)
	if ns == "" {
		ns = "default"
	}
	kc, _ := config["kubeconfig"].(string)
	return &k8sProbe{namespace: ns, name: name, kubeconfig: kc}, nil
}

func (p *k8sProbe) Check(ctx context.Context) (map[string]any, error) {
	args := []string{"get", "deployment", p.name, "-n", p.namespace, "-o", "json"}
	if p.kubeconfig != "" {
		args = append([]string{"--kubeconfig", p.kubeconfig}, args...)
	}

	out, err := exec.CommandContext(ctx, "kubectl", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("kubectl get deployment failed: %w", err)
	}

	var deployment struct {
		Spec struct {
			Replicas int32 `json:"replicas"`
		} `json:"spec"`
		Status struct {
			ReadyReplicas int32 `json:"readyReplicas"`
		} `json:"status"`
	}
	if err := json.Unmarshal(out, &deployment); err != nil {
		return nil, fmt.Errorf("failed to parse kubectl output: %w", err)
	}

	return map[string]any{
		"specReplicas":  deployment.Spec.Replicas,
		"readyReplicas": deployment.Status.ReadyReplicas,
	}, nil
}
