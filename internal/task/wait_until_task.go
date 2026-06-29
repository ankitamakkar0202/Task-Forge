package task

import (
	"bytes"
	"fmt"
	"text/template"
	"time"

	"github.com/ankitamakkar0202/TaskForge/internal/task/probe"
)

type waitUntilTask struct {
	probe               probe.Probe
	condition           string
	pollInterval        time.Duration
	maxConsecutiveErrors int
}

func NewWaitUntilTask(config map[string]any) (Handler, error) {
	probeType, _ := config["probe"].(string)
	if probeType == "" {
		return nil, fmt.Errorf("wait_until task requires 'probe' in config")
	}

	condition, _ := config["condition"].(string)
	if condition == "" {
		return nil, fmt.Errorf("wait_until task requires 'condition' in config")
	}

	pollSecs := 10
	if v, ok := config["poll_interval_seconds"].(float64); ok {
		pollSecs = int(v)
	}

	maxErrors := 3
	if v, ok := config["max_consecutive_errors"].(float64); ok {
		maxErrors = int(v)
	}

	p, err := probe.NewProbe(probeType, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create probe: %w", err)
	}

	return &waitUntilTask{
		probe:                p,
		condition:            condition,
		pollInterval:         time.Duration(pollSecs) * time.Second,
		maxConsecutiveErrors: maxErrors,
	}, nil
}

func (t *waitUntilTask) Execute(ctx TaskContext) TaskResult {
	startedAt := time.Now()
	ticker := time.NewTicker(t.pollInterval)
	defer ticker.Stop()

	consecutiveErrors := 0
	pollCount := 0
	var finalState map[string]any

	for {
		select {
		case <-ctx.Ctx.Done():
			return TaskResult{Error: ctx.Ctx.Err()}

		case <-ticker.C:
			pollCount++
			state, err := t.probe.Check(ctx.Ctx)
			if err != nil {
				consecutiveErrors++
				if consecutiveErrors >= t.maxConsecutiveErrors {
					return TaskResult{
						Error: fmt.Errorf("probe failed %d consecutive times: %w", consecutiveErrors, err),
					}
				}
				continue
			}
			consecutiveErrors = 0
			finalState = state

			met, err := t.evalCondition(state)
			if err != nil {
				return TaskResult{Error: fmt.Errorf("condition eval failed: %w", err)}
			}
			if met {
				return TaskResult{
					Output: map[string]any{
						"waited_seconds": time.Since(startedAt).Seconds(),
						"poll_count":     pollCount,
						"final_state":    finalState,
					},
				}
			}
		}
	}
}

func (t *waitUntilTask) evalCondition(state map[string]any) (bool, error) {
	tmpl, err := template.New("cond").Parse(t.condition)
	if err != nil {
		return false, err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, state); err != nil {
		return false, err
	}
	return buf.String() == "true", nil
}
