package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ankitamakkar0202/TaskForge/internal/apierror"
	"github.com/ankitamakkar0202/TaskForge/internal/engine"
	"github.com/ankitamakkar0202/TaskForge/internal/model"
	"github.com/ankitamakkar0202/TaskForge/internal/store"
	"github.com/ankitamakkar0202/TaskForge/internal/task"
)

type workflowHandler struct {
	wfStore  *store.InMemoryWorkflowStore
	registry *task.Registry
}

func newWorkflowHandler(wfStore *store.InMemoryWorkflowStore, registry *task.Registry) *workflowHandler {
	return &workflowHandler{wfStore: wfStore, registry: registry}
}

func (h *workflowHandler) register(w http.ResponseWriter, r *http.Request) {
	var def model.WorkflowDef
	if err := json.NewDecoder(r.Body).Decode(&def); err != nil {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeInvalidType,
			"request body is not valid JSON: "+err.Error(), nil)
		return
	}

	if def.ID == "" {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeMissingField,
			"field 'id' is required", map[string]any{"field": "id"})
		return
	}
	if len(def.Tasks) == 0 {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeMissingField,
			"workflow must define at least one task", map[string]any{"field": "tasks"})
		return
	}

	if err := engine.ValidateWorkflow(&def, h.registry); err != nil {
		if ve, ok := err.(*engine.ValidationError); ok {
			// Classify each error into the right bucket
			bucket, code := classifyValidationErrors(ve.Errors)
			apierror.Write(w, bucket, code,
				strings.Join(ve.Errors, "; "),
				map[string]any{"errors": ve.Errors})
			return
		}
		apierror.WriteInternal(w, err)
		return
	}

	if err := h.wfStore.Save(&def); err != nil {
		if strings.Contains(err.Error(), "duplicate_workflow_id") {
			apierror.Write(w, apierror.BucketConflict, apierror.CodeDuplicateWorkflow,
				"workflow '"+def.ID+"' already exists", map[string]any{"workflow_id": def.ID})
			return
		}
		apierror.WriteInternal(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(def)
}

func (h *workflowHandler) get(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/workflows/")
	if id == "" {
		apierror.Write(w, apierror.BucketValidation, apierror.CodeMissingField,
			"workflow id is required in path", nil)
		return
	}

	def, err := h.wfStore.Get(id)
	if err != nil {
		apierror.Write(w, apierror.BucketNotFound, apierror.CodeWorkflowNotFound,
			"workflow '"+id+"' does not exist", map[string]any{"workflow_id": id})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(def)
}

// classifyValidationErrors maps the first error message to the correct bucket/code.
func classifyValidationErrors(errors []string) (string, string) {
	for _, e := range errors {
		if strings.Contains(e, "cycle") {
			return apierror.BucketDAG, apierror.CodeCycleDetected
		}
		if strings.Contains(e, "unknown dependency") {
			return apierror.BucketDAG, apierror.CodeDanglingRef
		}
		if strings.Contains(e, "unknown type") {
			return apierror.BucketValidation, apierror.CodeUnknownTaskType
		}
	}
	return apierror.BucketValidation, apierror.CodeMissingField
}
