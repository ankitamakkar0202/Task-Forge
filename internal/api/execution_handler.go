package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ankitamakkar0202/TaskForge/internal/apierror"
	"github.com/ankitamakkar0202/TaskForge/internal/engine"
	"github.com/ankitamakkar0202/TaskForge/internal/model"
	"github.com/ankitamakkar0202/TaskForge/internal/store"
	"github.com/google/uuid"
)

type executionHandler struct {
	wfStore       *store.InMemoryWorkflowStore
	execStore     *store.InMemoryExecutionStore
	userIndex     *store.UserExecutionIndex
	approvalStore *store.ApprovalStore
	executor      *engine.Executor
}

func newExecutionHandler(
	wfStore *store.InMemoryWorkflowStore,
	execStore *store.InMemoryExecutionStore,
	userIndex *store.UserExecutionIndex,
	approvalStore *store.ApprovalStore,
	executor *engine.Executor,
) *executionHandler {
	return &executionHandler{
		wfStore:       wfStore,
		execStore:     execStore,
		userIndex:     userIndex,
		approvalStore: approvalStore,
		executor:      executor,
	}
}

func (h *executionHandler) start(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkflowID string `json:"workflow_id"`
		CreatedBy  string `json:"created_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeInvalidType,
			"request body is not valid JSON: "+err.Error(), nil)
		return
	}
	if body.WorkflowID == "" {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeMissingField,
			"field 'workflow_id' is required", map[string]any{"field": "workflow_id"})
		return
	}
	if body.CreatedBy == "" {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeMissingField,
			"field 'created_by' is required", map[string]any{"field": "created_by"})
		return
	}

	def, err := h.wfStore.Get(body.WorkflowID)
	if err != nil {
		apierror.Write(w, apierror.BucketNotFound, apierror.CodeWorkflowNotFound,
			"workflow '"+body.WorkflowID+"' does not exist",
			map[string]any{"workflow_id": body.WorkflowID})
		return
	}

	exec := &model.ExecutionState{
		ExecutionID: uuid.New().String(),
		WorkflowID:  body.WorkflowID,
		CreatedBy:   body.CreatedBy,
		Status:      model.ExecutionRunning,
		Tasks:       make(map[string]*model.TaskState),
		StartedAt:   time.Now(),
	}

	if err := h.execStore.Save(exec); err != nil {
		apierror.WriteInternal(w, err)
		return
	}

	h.userIndex.Add(body.CreatedBy, exec.ExecutionID)

	// Run the DAG in the background — use context.Background() so the execution
	// is NOT cancelled when the HTTP request context ends (which happens immediately
	// after the 202 response is sent). Cancellation is handled explicitly via
	// DELETE /executions/:id → executor.Cancel(id).
	go h.executor.Execute(context.Background(), exec, def)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]any{
		"execution_id": exec.ExecutionID,
		"workflow_id":  exec.WorkflowID,
		"created_by":   exec.CreatedBy,
		"status":       exec.Status,
		"started_at":   exec.StartedAt,
	})
}

func (h *executionHandler) get(w http.ResponseWriter, r *http.Request) {
	id := extractPathSegment(r.URL.Path, "/executions/", 0)
	exec, err := h.execStore.Get(id)
	if err != nil {
		apierror.Write(w, apierror.BucketNotFound, apierror.CodeExecutionNotFound,
			"execution '"+id+"' does not exist", map[string]any{"execution_id": id})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exec)
}

func (h *executionHandler) cancel(w http.ResponseWriter, r *http.Request) {
	id := extractPathSegment(r.URL.Path, "/executions/", 0)
	exec, err := h.execStore.Get(id)
	if err != nil {
		apierror.Write(w, apierror.BucketNotFound, apierror.CodeExecutionNotFound,
			"execution '"+id+"' does not exist", map[string]any{"execution_id": id})
		return
	}

	if exec.Status == model.ExecutionFinished || exec.Status == model.ExecutionStopped {
		apierror.Write(w, apierror.BucketStateError, apierror.CodeInvalidTransition,
			"cannot cancel execution with status '"+string(exec.Status)+"'",
			map[string]any{"execution_id": id, "current_status": exec.Status})
		return
	}

	// Signal cancellation — record is NEVER deleted
	h.executor.Cancel(id)
	exec.Status = model.ExecutionStopped
	h.execStore.Update(exec)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(exec)
}

func (h *executionHandler) resolveApproval(w http.ResponseWriter, r *http.Request) {
	// Path: /executions/:execID/approvals/:taskID
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/executions/"), "/")
	if len(parts) < 3 {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeMissingField,
			"path must be /executions/:id/approvals/:task_id", nil)
		return
	}
	execID := parts[0]
	taskID := parts[2]

	exec, err := h.execStore.Get(execID)
	if err != nil {
		apierror.Write(w, apierror.BucketNotFound, apierror.CodeExecutionNotFound,
			"execution '"+execID+"' does not exist", map[string]any{"execution_id": execID})
		return
	}

	ts, ok := exec.Tasks[taskID]
	if !ok {
		apierror.Write(w, apierror.BucketNotFound, apierror.CodeTaskNotFound,
			"task '"+taskID+"' not found in execution '"+execID+"'",
			map[string]any{"task_id": taskID})
		return
	}

	if ts.Status != model.TaskAwaitingApproval {
		apierror.Write(w, apierror.BucketStateError, apierror.CodeApprovalResolved,
			"task '"+taskID+"' is not awaiting approval (status: '"+string(ts.Status)+"')",
			map[string]any{"task_id": taskID, "current_status": ts.Status})
		return
	}

	var body struct {
		Approved bool   `json:"approved"`
		Approver string `json:"approver"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeInvalidType,
			"request body is not valid JSON: "+err.Error(), nil)
		return
	}

	if err := h.approvalStore.Resolve(execID, taskID, body.Approved); err != nil {
		apierror.Write(w, apierror.BucketStateError, apierror.CodeApprovalResolved,
			"approval could not be resolved: "+err.Error(), nil)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"execution_id": execID,
		"task_id":      taskID,
		"approved":     body.Approved,
		"approver":     body.Approver,
	})
}

func (h *executionHandler) listByUser(w http.ResponseWriter, r *http.Request) {
	userID := extractPathSegment(r.URL.Path, "/users/", 0)
	ids := h.userIndex.Get(userID)
	if len(ids) == 0 {
		apierror.Write(w, apierror.BucketNotFound, apierror.CodeUserNotFound,
			"no executions found for user '"+userID+"'",
			map[string]any{"user_id": userID})
		return
	}

	var executions []map[string]any
	for _, id := range ids {
		exec, err := h.execStore.Get(id)
		if err != nil {
			continue
		}
		executions = append(executions, map[string]any{
			"execution_id": exec.ExecutionID,
			"workflow_id":  exec.WorkflowID,
			"status":       exec.Status,
			"started_at":   exec.StartedAt,
			"finished_at":  exec.FinishedAt,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"user_id":    userID,
		"executions": executions,
	})
}

// extractPathSegment returns the Nth segment of a path after trimming the prefix.
func extractPathSegment(path, prefix string, n int) string {
	trimmed := strings.TrimPrefix(path, prefix)
	parts := strings.SplitN(trimmed, "/", n+2)
	if len(parts) > n {
		return parts[n]
	}
	return ""
}
