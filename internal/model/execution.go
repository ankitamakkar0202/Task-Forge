package model

import "time"

type ExecutionStatus string

const (
	ExecutionRunning  ExecutionStatus = "Running"
	ExecutionFinished ExecutionStatus = "Finished"
	ExecutionStopped  ExecutionStatus = "Stopped"
)

type TaskStatus string

const (
	TaskPending          TaskStatus = "Pending"
	TaskRunning          TaskStatus = "Running"
	TaskSuccess          TaskStatus = "Success"
	TaskFailed           TaskStatus = "Failed"
	TaskTimedOut         TaskStatus = "TimedOut"
	TaskCancelled        TaskStatus = "Cancelled"
	TaskSkipped          TaskStatus = "Skipped"
	TaskUpstreamFailure  TaskStatus = "UpstreamFailure"
	TaskAwaitingApproval TaskStatus = "AwaitingApproval"
)

type TaskState struct {
	TaskID             string         `json:"task_id"`
	Status             TaskStatus     `json:"status"`
	Output             map[string]any `json:"output,omitempty"`
	Error              *string        `json:"error,omitempty"`
	CancellationReason *string        `json:"cancellation_reason,omitempty"`
	Attempt            int            `json:"attempt"`
	StartedAt          *time.Time     `json:"started_at,omitempty"`
	FinishedAt         *time.Time     `json:"finished_at,omitempty"`
}

type ExecutionState struct {
	ExecutionID string                `json:"execution_id"`
	WorkflowID  string                `json:"workflow_id"`
	CreatedBy   string                `json:"created_by"`
	Status      ExecutionStatus       `json:"status"`
	Tasks       map[string]*TaskState `json:"tasks"`
	StartedAt   time.Time             `json:"started_at"`
	FinishedAt  *time.Time            `json:"finished_at,omitempty"`
}
