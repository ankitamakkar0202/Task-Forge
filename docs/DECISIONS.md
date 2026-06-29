# TaskForge — Design Decisions

## 1. Persistence: In-Memory Behind a Store Interface

All stores (`WorkflowStore`, `InMemoryExecutionStore`) are in-memory with a `sync.RWMutex`. The `WorkflowStore` is defined as an interface; concrete implementations are swappable without touching the engine or API layers.

**Why:** Keeps the MVP dependency-free and fast to iterate on. Swapping to PostgreSQL or Redis requires only a new implementation of the interface — no engine changes.

**Known limitation:** State is lost on restart. This is a v2 concern, documented explicitly.

---

## 2. Cycle Detection: DFS with 3-Color Marking

Implemented in `engine/dag.go` using WHITE/GRAY/BLACK coloring on a DFS traversal of the dependency graph. Runs at workflow registration time (not at execution time).

**Why:** O(V+E) — single pass over the graph. Produces a human-readable cycle path (`A → B → C → A`) rather than a generic error, which is immediately actionable for the workflow author.

---

## 3. Approval Identity: Free-Form Approver String

The `POST /executions/:id/approvals/:task_id` endpoint accepts `"approver": "john@example.com"` as a free-form string. No authentication is enforced on the approver identity.

**Why:** The spec is silent on authentication. A free-form string makes intent clear and produces auditable records without requiring an auth system. This is an explicit extension point — adding JWT validation or RBAC would replace only the API handler, not the engine.

---

## 4. Approval Timeout: Configurable Action

Per-task `timeout_action` config field supports:
- `"reject"` (default): task → Failed, downstream → UpstreamFailure
- `"skip"`: task → Skipped, downstream continues with null references
- `"escalate"`: fires a webhook, waits for a secondary timeout (v2 — documented, not implemented)

**Why:** Both reject and skip are legitimate depending on workflow criticality. The workflow author has the context to decide; the engine enforces the configured behavior via `time.AfterFunc`.

---

## 5. Partial Failure: Siblings Finish, Downstream Fails

When a task fails, its direct downstream tasks are marked `UpstreamFailure`. Sibling tasks (independent tasks already running) are allowed to complete — they are not cancelled.

**Why:** Cancelling siblings creates race conditions and discards potentially valuable output. Siblings have no dependency on the failed task, so stopping them is unnecessary and harmful. The execution status reflects `Stopped` if any task was cancelled/timed out.

---

## 6. Script Task Sandboxing: Host Process, v2 Concern

Script tasks run in the host process's user context via `os/exec`. No container isolation in v1.

**Why:** Container sandboxing via Docker SDK adds significant complexity and a heavy dependency. It is a natural v2 extension. The v1 approach is usable in controlled CI/CD environments where the host is already trusted. This is documented as a known limitation.

---

## 7. Conditional Execution: Go `text/template`

Task conditions are Go `text/template` expressions evaluated against the public shared state snapshot. The condition must render to exactly the string `"true"` to be considered met.

**Why:** No external DSL dependency. Templates are readable, testable with Go's standard library, and support the same syntax used in Helm charts and other DevOps tooling — familiar to the target audience.

---

## 8. DELETE = Cancel Only, Record Retained

`DELETE /executions/:id` sets execution status to `Stopped` and cancels all running task contexts. The execution record is **never removed** from the store.

**Why:** Audit trail and post-mortem debugging require the record to persist. Deleting an execution hides failure information. Hard deletion is not supported in v1.

---

## 9. User Execution Index: Ring Buffer, 20-Entry Cap

`UserExecutionIndex` maintains a `map[userID][]executionID` where each user's list is capped at 20 entries (newest first). On each new execution, the ID is prepended and the list is trimmed to 20.

**Why:** O(1) prepend + O(1) trim. Bounded memory regardless of execution volume. Sufficient for the "recent history" use case without requiring a full query interface.

---

## 10. API Error Design: Buckets + Specific Codes

Every error returns a structured envelope with `bucket` (category) and `code` (specific error). Clients branch on `bucket` for coarse handling and `code` for fine-grained logic.

`INTERNAL_ERROR` never exposes stack traces or internal state — only the `request_id` as a server-side log correlation handle.

**Why:** String-matching on `message` fields is fragile and breaks on any wording change. Stable `code` constants allow client code to handle specific cases (e.g., `IDEMPOTENCY_CONFLICT` should not be retried; `TASK_TIMEOUT` might be).

---

## 11. Retry Backoff: Full Jitter Exponential

Formula: `wait = random(0, min(maxBackoff, base * 2^attempt))`

This is AWS's "Full Jitter" strategy — the most effective approach for preventing thundering herd on a recovering service.

**Why:** Simple exponential backoff without jitter causes all retrying clients to wake at the same time, creating correlated burst traffic. Full jitter spreads retries uniformly across the window. The retry sleep uses `select { ctx.Done() | time.After(backoff) }` so a cancelled execution exits immediately without waiting out the full backoff.

---

## 12. Zombie Task Handling: Two-Phase Stop + Distinct Statuses

`TimedOut` and `Cancelled` are explicit `TaskStatus` values, distinct from `Failed`. Script tasks use a two-phase stop: SIGTERM → 5s grace period → SIGKILL.

For HTTP tasks, closing the context closes the TCP connection but the remote server may continue processing. Callers must use idempotency keys on non-idempotent operations — this is documented as a known limitation and enforced by the outbound idempotency key generation in the HTTP task handler.
