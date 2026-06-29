# TaskForge — Architecture

## Overview

TaskForge is an event-driven task orchestration engine that executes workflows modelled as Directed Acyclic Graphs (DAGs). It is designed for DevOps and platform teams managing multi-step processes such as deployments, database migrations, and incident-response runbooks.

---

## The Extensibility Seam — `task.Handler`

The core design guarantee is: **adding a new task type requires only writing a new file**. The engine source code is never modified.

```
internal/task/handler.go   ← the only interface the engine knows about
internal/task/registry.go  ← maps type strings to factory functions
cmd/server/main.go         ← the only place new types are registered
```

The `Handler` interface:
```go
type Handler interface {
    Execute(ctx TaskContext) TaskResult
}
```

`TaskContext` carries everything a handler needs: the execution/task IDs, attempt number, task-specific config, a `StateReader` for reading upstream outputs, and a `context.Context` for timeout/cancellation.

`TaskResult` carries the handler's output and any error.

**The engine imports only `task.Handler` and `task.Registry`** — never any concrete task implementation. The registry maps a string like `"http"` to a `Factory` function. When the engine needs to run a task, it calls `registry.Create(taskType, config)`. The factory is responsible for validating config and returning a `Handler`.

---

## DAG Execution Engine

### Validation (`engine/dag.go`)

Before a workflow is stored, it passes through four sequential checks:

1. **Duplicate task IDs** — fail fast, actionable error per duplicate
2. **Unknown task types** — checked against the registry (except `approval`, handled internally)
3. **Dangling references** — every `depends_on` entry must name a task that exists in the workflow
4. **Cycle detection** — DFS with WHITE/GRAY/BLACK node coloring; produces full cycle path on error (e.g., `"cycle detected: A → B → C → A"`)

### Concurrent Scheduling (`engine/executor.go`)

The executor runs a scheduling loop:

1. Find all tasks whose `depends_on` tasks are in a terminal state (Success, Failed, TimedOut, Cancelled, Skipped, UpstreamFailure)
2. Mark them as Running and launch each in a goroutine
3. Sleep 25ms and repeat until all tasks are terminal

Tasks with a failed/timed-out/cancelled upstream are marked `UpstreamFailure` immediately without running. Tasks with a skipped upstream are allowed to run — skipped is a conditional branch, not a failure.

Cancellation is propagated via `context.WithCancel`. Calling `executor.Cancel(executionID)` triggers the stored cancel function, which cancels the context tree for all running task goroutines simultaneously.

### Retries

Each task uses exponential backoff with full jitter:
```
wait = random(0, min(maxBackoff, baseBackoff * 2^attempt))
```
Retry sleep is `select`-ed against `ctx.Done()` so a cancellation during backoff exits immediately.

---

## Shared State Design (`engine/state.go`)

All inter-task data flows through `SharedState`:

```
SharedState
  data    map[string]any    ← public; keys: "outputs.<taskID>.<key>"
  secrets map[string]string ← raw secret values; never in data
  mu      sync.RWMutex
```

**Concurrency model:** Multiple goroutines may read simultaneously (RLock). Only one goroutine may write at a time (Lock). Since each task writes under its own namespace (`outputs.<taskID>.*`), key collisions are impossible by design — the mutex only prevents concurrent map writes from crashing.

**Secret redaction:** When a `vault_secret` task returns a `SecretString` value, it is stored in `secrets` and `"***REDACTED***"` appears in `data`. All API responses and logs see only the redacted value. Raw values are accessible only via `StateReader.GetSecret()` inside a task handler.

**Reference resolution:** `StateReader.Get(key)` returns `nil` for any key that does not exist — including outputs from skipped tasks. Downstream tasks must guard against nil in their condition templates.

---

## Approval Gate Mechanism

Approval tasks are handled directly by the executor, not via the `Handler` interface, because they need access to the `ApprovalStore` channel mechanism.

Flow:
1. Executor marks task as `AwaitingApproval` and calls `approvalStore.Register(execID, taskID)` to get a `chan bool`
2. Executor blocks on `select { case approved := <-ch | case <-ctx.Done() | case <-timer.C }`
3. API handler for `POST /executions/:id/approvals/:task_id` calls `approvalStore.Resolve(execID, taskID, approved)` which sends to the channel
4. Executor unblocks, sets task status to Success or Failed, resumes scheduling

---

## Two-Layer Idempotency

**Layer 1 — Inbound API:** Every POST request requires an `Idempotency-Key` header. The `idempotencyMiddleware` wraps the mux and caches responses in `IdempotencyStore` for 24 hours. Same key + same endpoint → replayed response. Same key + different endpoint → 409 conflict.

**Layer 2 — Outbound HTTP tasks:** Each HTTP task generates a deterministic key: `hex(SHA256(executionID + ":" + taskID + ":" + attempt))`. This is sent as the `Idempotency-Key` header to the external service so retries of the same attempt do not cause duplicate side effects.

---

## API Design

All errors return a structured envelope:
```json
{
  "error": {
    "bucket":     "DAG_ERROR",
    "code":       "DAG_CYCLE_DETECTED",
    "message":    "cycle detected: build → deploy → build",
    "details":    {},
    "request_id": "req-abc12345",
    "timestamp":  "2026-06-29T10:00:00Z"
  }
}
```

`INTERNAL_ERROR` never exposes stack traces or internal state — the `request_id` is the server-side correlation handle for log lookup.
