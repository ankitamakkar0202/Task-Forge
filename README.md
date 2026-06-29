# TaskForge

An event-driven task orchestration engine for DevOps and platform teams. TaskForge manages multi-step workflows — deployments, database migrations, incident-response runbooks — as Directed Acyclic Graphs (DAGs) with production-grade resiliency, secret management, and a clean extensibility model.

---

## Table of Contents

- [Features](#features)
- [Architecture](#architecture)
- [Project Structure](#project-structure)
- [Task Types](#task-types)
- [API Reference](#api-reference)
- [Error Handling](#error-handling)
- [Getting Started](#getting-started)
- [Configuration Examples](#configuration-examples)
- [Design Decisions](#design-decisions)

---

## Features

- **DAG Execution** — tasks run in dependency order; independent tasks run concurrently
- **Extensible Task System** — adding a new task type requires one new file and one line in `main.go`; the engine is never modified
- **Secret Management** — native HashiCorp Vault and AWS Secrets Manager integration; secrets are redacted in all API responses and logs
- **Resiliency** — per-task timeouts, configurable retries with full-jitter exponential backoff, graceful cancellation
- **Approval Gates** — pause a workflow for human approval via API; configurable timeout actions
- **Idempotency** — two-layer idempotency: inbound API keys + deterministic outbound keys on HTTP tasks
- **Bucketized Errors** — every error has a `bucket`, `code`, `message`, and `request_id` for structured client handling
- **User Execution History** — track the last 20 executions per user, exposed via API
- **State Visibility** — per-task statuses: `Pending`, `Running`, `Success`, `Failed`, `TimedOut`, `Cancelled`, `Skipped`, `UpstreamFailure`, `AwaitingApproval`

---

## Architecture

### Extensibility Seam

The `task.Handler` interface is the only contract between the engine and any task type:

```go
type Handler interface {
    Execute(ctx TaskContext) TaskResult
}
```

The engine never imports concrete task implementations. New task types register themselves in `main.go`:

```go
registry.Register("my_new_task", mynewpkg.New)
```

That is the entire change required to add a new task type.

### DAG Validation

Every workflow is validated before storage:

1. Duplicate task IDs
2. Unknown task types
3. Dangling dependency references
4. Cycle detection — DFS with WHITE/GRAY/BLACK coloring, returns the full cycle path

### Concurrent Execution

Independent tasks run in parallel goroutines. The scheduler loop polls for tasks whose dependencies are all in a terminal state and launches them immediately. Cancellation is propagated via `context.WithCancel` — cancelling an execution cancels all running task contexts simultaneously.

### Shared State

All inter-task data flows through a thread-safe `SharedState` with namespaced keys:

```
outputs.<task_id>.<key>
```

Multiple tasks can read concurrently (`sync.RWMutex` RLock). Writes are serialized (Lock). Since each task owns its own namespace, key collisions are impossible by design.

Secret values are stored separately and **never** appear in the public state map — all API responses show `***REDACTED***`.

---

## Project Structure

```
TaskForge/
├── cmd/
│   └── server/
│       └── main.go                  # Entry point — wires all dependencies
├── internal/
│   ├── api/
│   │   ├── routes.go                # HTTP router
│   │   ├── workflow_handler.go      # POST/GET /workflows
│   │   ├── execution_handler.go     # Execution lifecycle endpoints
│   │   └── middleware.go            # Idempotency middleware
│   ├── apierror/
│   │   ├── buckets.go               # Error bucket + code constants
│   │   └── response.go              # Structured JSON error envelope
│   ├── engine/
│   │   ├── dag.go                   # Validation + cycle detection
│   │   ├── executor.go              # Concurrent DAG runner
│   │   └── state.go                 # Thread-safe shared state
│   ├── model/
│   │   ├── workflow.go              # WorkflowDef, TaskDef structs
│   │   └── execution.go            # ExecutionState, TaskState, status enums
│   ├── store/
│   │   ├── workflow_store.go        # In-memory workflow store
│   │   ├── execution_store.go       # In-memory execution store
│   │   ├── approval_store.go        # Channel-based approval gate store
│   │   ├── idempotency_store.go     # API idempotency cache (24h TTL)
│   │   └── user_execution_index.go  # Per-user ring buffer (last 20)
│   └── task/
│       ├── handler.go               # Handler interface — THE SEAM
│       ├── registry.go              # Type string → Factory mapping
│       ├── http_task.go
│       ├── script_task.go
│       ├── k8s_apply_task.go
│       ├── slack_notify_task.go
│       ├── vault_secret_task.go
│       ├── wait_until_task.go
│       ├── secret/
│       │   ├── provider.go          # SecretProvider interface
│       │   ├── vault_provider.go    # HashiCorp Vault via HTTP API
│       │   └── aws_sm_provider.go   # AWS Secrets Manager via CLI
│       └── probe/
│           ├── probe.go             # Probe interface
│           ├── k8s_probe.go         # Kubernetes deployment readiness
│           └── http_probe.go        # HTTP endpoint polling
├── docs/
│   ├── ARCHITECTURE.md
│   ├── DECISIONS.md
│   └── TESTDESIGN.md
├── go.mod
└── go.sum
```

---

## Task Types

### `http` — HTTP Request

Makes an HTTP request to an external service. Auto-generates a deterministic `Idempotency-Key` header on every request so retries are safe.

```json
{
  "id": "call_api",
  "type": "http",
  "config": {
    "url": "https://api.example.com/deploy",
    "method": "POST",
    "headers": { "Authorization": "Bearer token123" },
    "body": "{\"env\": \"prod\"}"
  },
  "timeout_seconds": 30
}
```

**Output:** `status_code`, `body`, `headers`

---

### `script` — Shell Script

Executes a shell command. Supports secret injection into env vars via `{{ secret "key" }}` template syntax. Two-phase stop on cancellation: SIGTERM → 5s grace → SIGKILL.

```json
{
  "id": "run_migration",
  "type": "script",
  "config": {
    "command": "flyway migrate",
    "working_dir": "/app",
    "env": {
      "DB_PASS": "{{ secret \"outputs.fetch_creds.password\" }}"
    }
  },
  "timeout_seconds": 300
}
```

**Output:** `stdout`, `stderr`, `exit_code`

---

### `k8s_apply` — Kubernetes Manifest Apply

Applies a Kubernetes manifest via `kubectl apply`. Respects task timeout and cancellation.

```json
{
  "id": "deploy_app",
  "type": "k8s_apply",
  "config": {
    "namespace": "prod",
    "manifest": "apiVersion: apps/v1\nkind: Deployment\n..."
  }
}
```

**Output:** `namespace`, `applied`, `kubectl_output`

---

### `slack_notify` — Slack Notification

Posts a message to a Slack webhook. Used for incident-response runbook notifications.

```json
{
  "id": "notify_team",
  "type": "slack_notify",
  "config": {
    "webhook_url": "https://hooks.slack.com/services/...",
    "message": "Deployment to prod completed successfully",
    "channel": "#deployments",
    "username": "TaskForge"
  }
}
```

**Output:** `delivered`, `status_code`

---

### `vault_secret` — Secret Retrieval

Fetches secrets from HashiCorp Vault or AWS Secrets Manager at runtime. Secret values are **never** stored in plaintext — all outputs serialize as `***REDACTED***`. Downstream tasks access raw values via the `{{ secret "key" }}` template in `script` task env vars.

```json
{
  "id": "fetch_db_creds",
  "type": "vault_secret",
  "config": {
    "provider": "hashicorp_vault",
    "secret_path": "secret/data/prod/db",
    "keys": ["username", "password"],
    "vault_addr": "https://vault.internal:8200",
    "vault_token_env": "VAULT_TOKEN"
  }
}
```

Supported providers: `hashicorp_vault`, `aws_secrets_manager`

**Output:** `<key>: "***REDACTED***"` for each requested key

---

### `wait_until` — Polling / Readiness Gate

Polls an external resource on a configurable interval until a condition template evaluates to `true`. Handles transient errors gracefully via `max_consecutive_errors`. Exits cleanly on timeout or cancellation.

```json
{
  "id": "wait_for_rollout",
  "type": "wait_until",
  "config": {
    "probe": "k8s_deployment",
    "namespace": "prod",
    "name": "my-app",
    "condition": "{{ eq .readyReplicas .specReplicas }}",
    "poll_interval_seconds": 10,
    "max_consecutive_errors": 3
  },
  "timeout_seconds": 300
}
```

Supported probes: `k8s_deployment`, `http`

**Output:** `waited_seconds`, `poll_count`, `final_state`

---

### `approval` — Human Approval Gate

Pauses the workflow and waits for a human to approve or reject via API. Configure what happens on timeout.

```json
{
  "id": "gate_prod",
  "type": "approval",
  "depends_on": ["run_tests"],
  "timeout_seconds": 3600,
  "config": {
    "timeout_action": "reject"
  }
}
```

`timeout_action` options: `reject` (default), `skip`

---

## API Reference

All `POST` requests require an `Idempotency-Key` header.

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/workflows` | Register a workflow definition |
| `GET` | `/workflows/:id` | Retrieve a workflow definition |
| `POST` | `/executions` | Start a workflow execution |
| `GET` | `/executions/:id` | Get full execution state and task statuses |
| `DELETE` | `/executions/:id` | Cancel a running execution (record is never deleted) |
| `POST` | `/executions/:id/approvals/:task_id` | Resolve an approval gate |
| `GET` | `/users/:user_id/executions` | Last 20 executions created by a user |

### Start Execution

```http
POST /executions
Idempotency-Key: <uuid>
Content-Type: application/json

{
  "workflow_id": "deploy-pipeline",
  "created_by": "user-123"
}
```

Response `202 Accepted`:
```json
{
  "execution_id": "550e8400-e29b-41d4-a716-446655440000",
  "workflow_id": "deploy-pipeline",
  "created_by": "user-123",
  "status": "Running",
  "started_at": "2026-06-29T10:00:00Z"
}
```

### Resolve Approval

```http
POST /executions/:id/approvals/:task_id
Content-Type: application/json

{
  "approved": true,
  "approver": "john@example.com"
}
```

---

## Error Handling

All errors return a structured envelope:

```json
{
  "error": {
    "bucket": "DAG_ERROR",
    "code": "DAG_CYCLE_DETECTED",
    "message": "cycle detected: build → deploy → build",
    "details": {
      "cycle_path": ["build", "deploy", "build"]
    },
    "request_id": "req-7f3a91c4",
    "timestamp": "2026-06-29T10:00:00Z"
  }
}
```

| Bucket | HTTP Status | When |
|--------|------------|------|
| `VALIDATION_ERROR` | 400 | Missing fields, wrong types, malformed JSON |
| `DAG_ERROR` | 422 | Cycle detected, dangling reference, unknown task type |
| `NOT_FOUND` | 404 | Workflow / execution / user not found |
| `CONFLICT` | 409 | Duplicate workflow ID, idempotency key reused with different body |
| `STATE_ERROR` | 409 | Invalid state transition, approval already resolved |
| `EXECUTION_ERROR` | 422 | Task failure, upstream failure, condition eval error |
| `TIMEOUT_ERROR` | 408 | Task or approval window timed out |
| `INTERNAL_ERROR` | 500 | Unexpected server error (use `request_id` to correlate logs) |

---

## Getting Started

### Prerequisites

- Go 1.22+
- Git

### Run Locally

```bash
git clone https://github.com/ankitamakkar0202/TaskForge.git
cd TaskForge
git checkout dev
go mod tidy
go run ./cmd/server
```

Server starts on `:8080`.

### Register a Workflow

```bash
curl -X POST http://localhost:8080/workflows \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{
    "id": "deploy-pipeline",
    "tasks": [
      {
        "id": "fetch_creds",
        "type": "vault_secret",
        "config": {
          "provider": "hashicorp_vault",
          "secret_path": "secret/data/prod/db",
          "keys": ["password"]
        }
      },
      {
        "id": "deploy",
        "type": "http",
        "depends_on": ["fetch_creds"],
        "config": {
          "url": "https://deploy.internal/trigger",
          "method": "POST"
        },
        "retry": { "max_attempts": 3, "base_backoff_seconds": 2, "max_backoff_seconds": 30 },
        "timeout_seconds": 60
      },
      {
        "id": "wait_ready",
        "type": "wait_until",
        "depends_on": ["deploy"],
        "config": {
          "probe": "k8s_deployment",
          "namespace": "prod",
          "name": "my-app",
          "condition": "{{ eq .readyReplicas .specReplicas }}",
          "poll_interval_seconds": 10
        },
        "timeout_seconds": 300
      },
      {
        "id": "notify",
        "type": "slack_notify",
        "depends_on": ["wait_ready"],
        "config": {
          "webhook_url": "https://hooks.slack.com/services/...",
          "message": "Deployment complete!"
        }
      }
    ]
  }'
```

### Start an Execution

```bash
curl -X POST http://localhost:8080/executions \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{ "workflow_id": "deploy-pipeline", "created_by": "user-123" }'
```

### Monitor Progress

```bash
curl http://localhost:8080/executions/<execution_id>
```

---

## Configuration Examples

### Retry Policy

```json
"retry": {
  "max_attempts": 5,
  "base_backoff_seconds": 1,
  "max_backoff_seconds": 60
}
```

Backoff uses full-jitter exponential: `random(0, min(max, base × 2^attempt))` — prevents thundering herd on recovering services.

### Conditional Execution

Tasks can declare a Go `text/template` condition. The task is `Skipped` if the condition does not evaluate to `"true"`:

```json
"condition": "{{ eq (index . \"outputs.build.exit_code\") 0 }}"
```

### Approval Gate with Escalation Timeout

```json
{
  "id": "prod_gate",
  "type": "approval",
  "timeout_seconds": 1800,
  "config": { "timeout_action": "reject" }
}
```

---

## Design Decisions

Key decisions are documented in [`docs/DECISIONS.md`](docs/DECISIONS.md). Notable choices:

- **Cancel-only DELETE** — `DELETE /executions/:id` stops the run but retains the record for audit and post-mortem
- **Full-jitter backoff** — prevents correlated retry bursts from DDOS-ing a recovering service
- **`context.Background()` for executions** — execution goroutines must outlive the HTTP request that started them
- **Approval via channels** — the executor blocks on a `chan bool`; the API sends to it via `ApprovalStore`
- **In-memory stores behind interfaces** — swappable to PostgreSQL/Redis without touching engine code

See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) for the full engine design and [`docs/TESTDESIGN.md`](docs/TESTDESIGN.md) for the testing strategy.

---

## Tech Stack

- **Language:** Go 1.22
- **HTTP:** `net/http` standard library (no external router)
- **Concurrency:** goroutines + `sync.RWMutex` + `context` package
- **Secret Providers:** HashiCorp Vault (HTTP API), AWS Secrets Manager (CLI)
- **K8s Integration:** `kubectl` CLI
- **Dependencies:** `github.com/google/uuid` only
