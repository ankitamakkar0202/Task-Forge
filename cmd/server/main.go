package main

import (
	"log"
	"net/http"
	"time"

	"github.com/ankitamakkar0202/TaskForge/internal/api"
	"github.com/ankitamakkar0202/TaskForge/internal/engine"
	"github.com/ankitamakkar0202/TaskForge/internal/store"
	"github.com/ankitamakkar0202/TaskForge/internal/task"
)

func main() {
	// Stores
	wfStore := store.NewWorkflowStore()
	execStore := store.NewExecutionStore()
	userIndex := store.NewUserExecutionIndex()
	idempStore := store.NewIdempotencyStore()
	approvalStore := store.NewApprovalStore()

	// Task registry — add new task types here; engine code is never modified
	registry := task.NewRegistry()
	registry.Register("http", task.NewHTTPTask)
	registry.Register("script", task.NewScriptTask)
	registry.Register("k8s_apply", task.NewK8sApplyTask)
	registry.Register("slack_notify", task.NewSlackNotifyTask)
	registry.Register("vault_secret", task.NewVaultSecretTask)
	registry.Register("wait_until", task.NewWaitUntilTask)

	// Engine
	executor := engine.NewExecutor(registry, approvalStore)

	// Background cleanup for expired idempotency records
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			idempStore.Cleanup()
		}
	}()

	// HTTP server
	router := api.NewRouter(wfStore, execStore, userIndex, idempStore, approvalStore, executor, registry)

	addr := ":8080"
	log.Printf("TaskForge listening on %s", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
