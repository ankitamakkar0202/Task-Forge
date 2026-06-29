package api

import (
	"net/http"
	"strings"

	"github.com/ankitamakkar0202/TaskForge/internal/engine"
	"github.com/ankitamakkar0202/TaskForge/internal/store"
	"github.com/ankitamakkar0202/TaskForge/internal/task"
)

func NewRouter(
	wfStore *store.InMemoryWorkflowStore,
	execStore *store.InMemoryExecutionStore,
	userIndex *store.UserExecutionIndex,
	idempStore *store.IdempotencyStore,
	approvalStore *store.ApprovalStore,
	executor *engine.Executor,
	registry *task.Registry,
) http.Handler {
	wfH := newWorkflowHandler(wfStore, registry)
	execH := newExecutionHandler(wfStore, execStore, userIndex, approvalStore, executor)

	mux := http.NewServeMux()

	// Workflow routes
	mux.HandleFunc("/workflows", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workflows" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodPost:
			wfH.register(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/workflows/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			wfH.get(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Execution routes
	mux.HandleFunc("/executions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/executions" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodPost:
			execH.start(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/executions/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// POST /executions/:id/approvals/:task_id
		if strings.Contains(path, "/approvals/") {
			if r.Method == http.MethodPost {
				execH.resolveApproval(w, r)
			} else {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}

		// GET|DELETE /executions/:id
		switch r.Method {
		case http.MethodGet:
			execH.get(w, r)
		case http.MethodDelete:
			execH.cancel(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// User execution history
	mux.HandleFunc("/users/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			execH.listByUser(w, r)
		} else {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	return idempotencyMiddleware(idempStore)(mux)
}
