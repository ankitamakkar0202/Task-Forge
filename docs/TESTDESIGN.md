# TaskForge — Test Design

## Philosophy

Tests verify behaviour, not implementation. The goal is confidence that the orchestration engine makes correct decisions — not line coverage. Table-driven tests are preferred throughout.

---

## 1. DAG Validation Unit Tests (`engine/dag_test.go`)

Test `ValidateWorkflow` exhaustively with table-driven cases:

| Case | Input | Expected |
|------|-------|----------|
| Valid linear DAG | A → B → C | nil |
| Valid concurrent DAG | A, B both → C | nil |
| Direct cycle | A → B → A | ValidationError with cycle path |
| Indirect cycle | A → B → C → A | ValidationError with full path |
| Self-loop | A → A | ValidationError |
| Dangling reference | B depends on "missing" | ValidationError with task ID and unknown dep |
| Unknown task type | type: "ftp_upload" | ValidationError with type name |
| Duplicate task ID | two tasks with id "build" | ValidationError |
| Multiple errors | dangling + unknown type | ValidationError with both messages |

---

## 2. SharedState Unit Tests (`engine/state_test.go`)

| Case | Behaviour |
|------|-----------|
| Concurrent writes from N goroutines | No race condition (run with `-race`) |
| SecretString stored | Value in `data` is `"***REDACTED***"` |
| SecretString GetSecret | Returns raw value |
| Regular value stored | Readable via Get |
| Condition `"true"` | EvalCondition returns true |
| Condition `"false"` | EvalCondition returns false |
| Condition referencing state key | Interpolated correctly |
| Condition referencing missing key | Returns false, no error |
| Invalid template syntax | Returns error |

Run state tests with `-race` flag to catch concurrent access bugs.

---

## 3. Executor Integration Tests (`engine/executor_test.go`)

Build a real in-memory executor with mock task handlers (return immediately with configured output/error). Test full DAG runs end-to-end.

| Case | Workflow | Expected |
|------|----------|----------|
| Linear success | A → B → C, all succeed | All tasks Success, execution Finished |
| Concurrent success | A and B → C | A and B run concurrently, C runs after both |
| Upstream failure propagation | A fails, B depends on A | B = UpstreamFailure |
| Sibling not cancelled | A and B independent, A fails | B still completes |
| Skipped upstream | A skipped (condition false), B depends on A | B runs, A ref = null |
| Retry on transient error | Task fails twice, succeeds 3rd | Attempt=3, status=Success |
| Retry exhausted | Task fails all attempts | Status=Failed, attempt=maxAttempts |
| Timeout fires | Task sleeps longer than timeout | Status=TimedOut, reason="timeout" |
| Cancellation | Cancel execution mid-run | Running tasks = Cancelled, execution = Stopped |
| Cancellation during backoff | Cancel while task sleeping in retry | Exits immediately |
| Approval gate success | Gate task, resolve approved=true | Task=Success, downstream runs |
| Approval gate rejected | Resolve approved=false | Task=Failed, downstream=UpstreamFailure |
| Approval timeout reject | No resolution, timeout fires | Task=Failed |
| Approval timeout skip | timeout_action=skip, no resolution | Task=Skipped |

---

## 4. API Handler Tests (`internal/api/*_test.go`)

Use `net/http/httptest` — no real network, no external dependencies.

### Idempotency Tests
| Case | Expected |
|------|----------|
| POST without Idempotency-Key | 400 MISSING_REQUIRED_FIELD |
| POST with key, first request | 201, response cached |
| POST with same key, same endpoint | 200, body replayed, `Idempotency-Replayed: true` header |
| POST with same key, different endpoint | 409 IDEMPOTENCY_CONFLICT |

### Workflow Handler Tests
| Case | Expected |
|------|----------|
| POST /workflows valid | 201, workflow stored |
| POST /workflows missing id | 400 MISSING_REQUIRED_FIELD |
| POST /workflows duplicate id | 409 DUPLICATE_WORKFLOW_ID |
| POST /workflows cycle | 422 DAG_CYCLE_DETECTED with cycle path in details |
| POST /workflows dangling ref | 422 DANGLING_DEPENDENCY_REF |
| GET /workflows/:id exists | 200, workflow definition |
| GET /workflows/:id not found | 404 WORKFLOW_NOT_FOUND |

### Execution Handler Tests
| Case | Expected |
|------|----------|
| POST /executions valid | 202, execution_id returned |
| POST /executions missing workflow_id | 400 MISSING_REQUIRED_FIELD |
| POST /executions missing created_by | 400 MISSING_REQUIRED_FIELD |
| POST /executions unknown workflow | 404 WORKFLOW_NOT_FOUND |
| GET /executions/:id | 200, full state |
| GET /executions/:id not found | 404 EXECUTION_NOT_FOUND |
| DELETE /executions/:id running | 200, status=Stopped |
| DELETE /executions/:id finished | 409 INVALID_STATE_TRANSITION |
| POST /executions/:id/approvals/:task_id awaiting | 200 |
| POST /executions/:id/approvals/:task_id not awaiting | 409 APPROVAL_ALREADY_RESOLVED |
| GET /users/:id/executions with history | 200, list of last 20 |
| GET /users/:id/executions no history | 404 USER_NOT_FOUND |

---

## 5. Task Handler Tests

Each handler is tested in isolation with a mock `StateReader` and a real `context.Context`.

### HTTP Task (`task/http_task_test.go`)
Use `httptest.NewServer` as the target:
- 200 response → Success with correct output fields
- 404/500 response → Failed with status_code in output
- Context cancelled → TaskResult.Error = context.Canceled
- Idempotency-Key header is present on every request

### Script Task (`task/script_task_test.go`)
- `echo hello` → Success, stdout="hello\n", exit_code=0
- `exit 1` → Failed, exit_code=1
- Long sleep + context cancel → two-phase stop fires, returns context error

### Vault Secret Task (`task/vault_secret_task_test.go`)
Use `httptest.NewServer` to mock the Vault API:
- Valid secret → output values are `SecretString`, marshal to `***REDACTED***`
- Missing key → Failed with clear error message
- Vault returns 403 → Failed with status code in error

### Wait Until Task (`task/wait_until_task_test.go`)
Use a mock `Probe` that returns configurable states:
- Condition met on first poll → Success with poll_count=1
- Condition met after N polls → Success with correct waited_seconds
- Consecutive errors exceed max → Failed
- Context deadline → TaskResult.Error = DeadlineExceeded

---

## 6. Running Tests

```bash
# All tests
go test ./...

# With race detector (required for SharedState and executor tests)
go test -race ./...

# Specific package
go test -race ./internal/engine/...

# Verbose output
go test -v -race ./...
```

Tests must pass with `-race` flag. Any data race is a bug.
