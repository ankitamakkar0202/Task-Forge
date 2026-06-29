package engine

import (
	"bytes"
	"fmt"
	"sync"
	"text/template"

	"github.com/ankitamakkar0202/TaskForge/internal/task"
)

// SharedState is the thread-safe store for all inter-task data passing.
// Outputs are stored under namespaced keys: outputs.<taskID>.<key>
// Secret values live in a separate map and never appear in the public data map.
type SharedState struct {
	mu      sync.RWMutex
	data    map[string]any    // public values; secrets show as ***REDACTED***
	secrets map[string]string // raw secret values, accessible only via GetSecret
}

func NewSharedState() *SharedState {
	return &SharedState{
		data:    make(map[string]any),
		secrets: make(map[string]string),
	}
}

// MergeOutput writes a task's output into shared state under outputs.<taskID>.<key>.
// SecretString values are stored in the secrets map; all others go into data.
func (s *SharedState) MergeOutput(taskID string, output map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range output {
		key := fmt.Sprintf("outputs.%s.%s", taskID, k)
		if secret, ok := v.(task.SecretString); ok {
			s.secrets[key] = secret.Value()
			s.data[key] = "***REDACTED***"
		} else {
			s.data[key] = v
		}
	}
}

// Get returns a value from the public data map.
// Returns nil if the key does not exist (Skipped upstream produces null references).
func (s *SharedState) Get(key string) any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data[key]
}

// GetSecret returns the raw secret value for a key, bypassing redaction.
// Only callable from within task handler Execute methods.
func (s *SharedState) GetSecret(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.secrets[key]
	return v, ok
}

// EvalCondition evaluates a Go text/template expression against a snapshot of data.
// Returns true only if the rendered output is exactly the string "true".
func (s *SharedState) EvalCondition(condition string) (bool, error) {
	s.mu.RLock()
	snapshot := make(map[string]any, len(s.data))
	for k, v := range s.data {
		snapshot[k] = v
	}
	s.mu.RUnlock()

	tmpl, err := template.New("cond").Parse(condition)
	if err != nil {
		return false, fmt.Errorf("condition parse error: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, snapshot); err != nil {
		return false, fmt.Errorf("condition eval error: %w", err)
	}

	return buf.String() == "true", nil
}

// Snapshot returns a copy of the public data map (secrets already redacted).
func (s *SharedState) Snapshot() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]any, len(s.data))
	for k, v := range s.data {
		out[k] = v
	}
	return out
}
