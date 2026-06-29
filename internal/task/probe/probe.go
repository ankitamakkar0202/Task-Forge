package probe

import (
	"context"
	"fmt"
)

// Probe is the extensibility seam for wait_until polling targets.
// Adding a new target (e.g., database readiness, queue depth) requires
// only a new file implementing this interface.
type Probe interface {
	Check(ctx context.Context) (map[string]any, error)
}

func NewProbe(probeType string, config map[string]any) (Probe, error) {
	switch probeType {
	case "k8s_deployment":
		return newK8sProbe(config)
	case "http":
		return newHTTPProbe(config)
	default:
		return nil, fmt.Errorf("unknown probe type: %s", probeType)
	}
}
