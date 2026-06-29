package apierror

const (
	BucketValidation = "VALIDATION_ERROR"
	BucketDAG        = "DAG_ERROR"
	BucketNotFound   = "NOT_FOUND"
	BucketConflict   = "CONFLICT"
	BucketStateError = "STATE_ERROR"
	BucketExecution  = "EXECUTION_ERROR"
	BucketTimeout    = "TIMEOUT_ERROR"
	BucketInternal   = "INTERNAL_ERROR"
)

const (
	CodeMissingField    = "MISSING_REQUIRED_FIELD"
	CodeInvalidType     = "INVALID_FIELD_TYPE"
	CodeUnknownTaskType = "UNKNOWN_TASK_TYPE"

	CodeCycleDetected = "DAG_CYCLE_DETECTED"
	CodeDanglingRef   = "DANGLING_DEPENDENCY_REF"

	CodeWorkflowNotFound  = "WORKFLOW_NOT_FOUND"
	CodeExecutionNotFound = "EXECUTION_NOT_FOUND"
	CodeUserNotFound      = "USER_NOT_FOUND"
	CodeTaskNotFound      = "TASK_NOT_FOUND"

	CodeDuplicateWorkflow   = "DUPLICATE_WORKFLOW_ID"
	CodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"

	CodeInvalidTransition = "INVALID_STATE_TRANSITION"
	CodeApprovalResolved  = "APPROVAL_ALREADY_RESOLVED"

	CodeUpstreamFailure    = "UPSTREAM_FAILURE"
	CodeConditionEvalFailed = "CONDITION_EVAL_FAILED"

	CodeTaskTimeout     = "TASK_TIMEOUT"
	CodeApprovalTimeout = "APPROVAL_TIMEOUT"

	CodeUnexpected = "UNEXPECTED_ERROR"
)
