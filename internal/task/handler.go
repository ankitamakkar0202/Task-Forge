package task

import "context"

// SecretString wraps a secret value and redacts itself in all JSON serialization.
// Raw values are only accessible via Value(), never via the JSON representation.
type SecretString struct{ raw string }

func NewSecretString(v string) SecretString { return SecretString{raw: v} }

func (s SecretString) MarshalJSON() ([]byte, error) { return []byte(`"***REDACTED***"`), nil }

func (s SecretString) Value() string { return s.raw }

// StateReader provides read-only access to shared execution state.
// GetSecret is the only way to access raw secret values inside a handler.
type StateReader interface {
	Get(key string) any
	GetSecret(key string) (string, bool)
	EvalCondition(condition string) (bool, error)
}

// TaskContext is the complete input passed to every task handler.
type TaskContext struct {
	ExecutionID string
	TaskID      string
	Attempt     int
	Config      map[string]any
	State       StateReader
	Ctx         context.Context
}

// TaskResult is the output returned by every task handler.
type TaskResult struct {
	Output map[string]any
	Error  error
}

// Handler is the single interface all task types must implement.
// Adding a new task type requires only a new file implementing this interface
// and one registry.Register call in main — the engine is never modified.
type Handler interface {
	Execute(ctx TaskContext) TaskResult
}

// Factory constructs a Handler from task-specific config.
type Factory func(config map[string]any) (Handler, error)
