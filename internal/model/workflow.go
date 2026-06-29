package model

type RetryPolicy struct {
	MaxAttempts        int `json:"max_attempts"`
	BaseBackoffSeconds int `json:"base_backoff_seconds"`
	MaxBackoffSeconds  int `json:"max_backoff_seconds"`
}

type TaskDef struct {
	ID             string         `json:"id"`
	Type           string         `json:"type"`
	Config         map[string]any `json:"config,omitempty"`
	DependsOn      []string       `json:"depends_on,omitempty"`
	Retry          *RetryPolicy   `json:"retry,omitempty"`
	TimeoutSeconds int            `json:"timeout_seconds,omitempty"`
	Condition      string         `json:"condition,omitempty"`
}

type WorkflowDef struct {
	ID    string    `json:"id"`
	Tasks []TaskDef `json:"tasks"`
}
