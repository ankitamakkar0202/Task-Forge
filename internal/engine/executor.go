package engine

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/ankitamakkar0202/TaskForge/internal/model"
	"github.com/ankitamakkar0202/TaskForge/internal/store"
	"github.com/ankitamakkar0202/TaskForge/internal/task"
)

// Executor runs a workflow DAG concurrently, respecting dependency order,
// timeouts, retries, cancellation, and approval gates.
type Executor struct {
	registry      *task.Registry
	approvalStore *store.ApprovalStore
	cancelFuncs   sync.Map // executionID -> context.CancelFunc
}

func NewExecutor(registry *task.Registry, approvalStore *store.ApprovalStore) *Executor {
	return &Executor{registry: registry, approvalStore: approvalStore}
}

// Cancel signals graceful cancellation of a running execution.
func (e *Executor) Cancel(executionID string) {
	if cancel, ok := e.cancelFuncs.Load(executionID); ok {
		cancel.(context.CancelFunc)()
	}
}

// Execute runs the DAG. It is intended to be called in a goroutine; the API
// returns 202 immediately after calling go executor.Execute(...).
func (e *Executor) Execute(ctx context.Context, exec *model.ExecutionState, def *model.WorkflowDef) {
	execCtx, cancel := context.WithCancel(ctx)
	e.cancelFuncs.Store(exec.ExecutionID, cancel)
	defer func() {
		cancel()
		e.cancelFuncs.Delete(exec.ExecutionID)
	}()

	sharedState := NewSharedState()

	taskMap := make(map[string]*model.TaskDef, len(def.Tasks))
	for i := range def.Tasks {
		taskMap[def.Tasks[i].ID] = &def.Tasks[i]
		exec.Tasks[def.Tasks[i].ID] = &model.TaskState{
			TaskID: def.Tasks[i].ID,
			Status: model.TaskPending,
		}
	}

	e.schedule(execCtx, exec, taskMap, sharedState)

	now := time.Now()
	exec.FinishedAt = &now
	exec.Status = finalStatus(exec.Tasks)
}

func (e *Executor) schedule(
	ctx context.Context,
	exec *model.ExecutionState,
	taskMap map[string]*model.TaskDef,
	state *SharedState,
) {
	var wg sync.WaitGroup
	completed := sync.Map{}
	totalTasks := len(taskMap)

	for {
		// Count completed tasks
		doneCount := 0
		completed.Range(func(_, _ any) bool { doneCount++; return true })
		if doneCount == totalTasks {
			break
		}

		// Find tasks ready to run
		var ready []*model.TaskDef
		for id, t := range taskMap {
			if _, done := completed.Load(id); done {
				continue
			}
			if exec.Tasks[id].Status != model.TaskPending {
				continue
			}
			if allDepsTerminal(t.DependsOn, exec.Tasks) {
				ready = append(ready, t)
			}
		}

		if len(ready) == 0 {
			// Check if anything is still running
			anyRunning := false
			for _, ts := range exec.Tasks {
				if ts.Status == model.TaskRunning || ts.Status == model.TaskAwaitingApproval {
					anyRunning = true
					break
				}
			}
			if !anyRunning {
				// Mark remaining pending tasks as UpstreamFailure
				reason := "upstream_failure"
				for id, ts := range exec.Tasks {
					if ts.Status == model.TaskPending {
						ts.Status = model.TaskUpstreamFailure
						ts.CancellationReason = &reason
						completed.Store(id, true)
					}
				}
				break
			}
			time.Sleep(25 * time.Millisecond)
			continue
		}

		for _, t := range ready {
			t := t
			exec.Tasks[t.ID].Status = model.TaskRunning
			wg.Add(1)
			go func() {
				defer wg.Done()
				e.runTask(ctx, exec, t, state)
				completed.Store(t.ID, true)
			}()
		}
	}

	wg.Wait()
}

func (e *Executor) runTask(
	ctx context.Context,
	exec *model.ExecutionState,
	t *model.TaskDef,
	state *SharedState,
) {
	ts := exec.Tasks[t.ID]
	now := time.Now()
	ts.StartedAt = &now

	// Mark tasks with failed upstream as UpstreamFailure
	for _, dep := range t.DependsOn {
		switch exec.Tasks[dep].Status {
		case model.TaskFailed, model.TaskTimedOut, model.TaskCancelled, model.TaskUpstreamFailure:
			reason := "upstream_failure"
			ts.Status = model.TaskUpstreamFailure
			ts.CancellationReason = &reason
			finishedAt := time.Now()
			ts.FinishedAt = &finishedAt
			return
		}
		// TaskSkipped upstream is fine — reference resolves to null
	}

	// Evaluate condition
	if t.Condition != "" {
		met, err := state.EvalCondition(t.Condition)
		if err != nil {
			errStr := err.Error()
			ts.Status = model.TaskFailed
			ts.Error = &errStr
			finishedAt := time.Now()
			ts.FinishedAt = &finishedAt
			return
		}
		if !met {
			ts.Status = model.TaskSkipped
			finishedAt := time.Now()
			ts.FinishedAt = &finishedAt
			return
		}
	}

	// Approval tasks are handled by the executor directly because they need
	// channel access from ApprovalStore — delegating to a Handler would
	// require exposing the store to the task package, breaking the seam.
	if t.Type == "approval" {
		e.runApproval(ctx, exec.ExecutionID, t, ts)
		return
	}

	handler, err := e.registry.Create(t.Type, t.Config)
	if err != nil {
		errStr := err.Error()
		ts.Status = model.TaskFailed
		ts.Error = &errStr
		finishedAt := time.Now()
		ts.FinishedAt = &finishedAt
		return
	}

	e.executeWithRetry(ctx, exec.ExecutionID, t, ts, handler, state)
}

func (e *Executor) executeWithRetry(
	ctx context.Context,
	executionID string,
	t *model.TaskDef,
	ts *model.TaskState,
	handler task.Handler,
	state *SharedState,
) {
	maxAttempts := 1
	baseBackoff := time.Second
	maxBackoff := 60 * time.Second

	if t.Retry != nil {
		if t.Retry.MaxAttempts > 0 {
			maxAttempts = t.Retry.MaxAttempts
		}
		if t.Retry.BaseBackoffSeconds > 0 {
			baseBackoff = time.Duration(t.Retry.BaseBackoffSeconds) * time.Second
		}
		if t.Retry.MaxBackoffSeconds > 0 {
			maxBackoff = time.Duration(t.Retry.MaxBackoffSeconds) * time.Second
		}
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		ts.Attempt = attempt

		taskCtx := ctx
		var cancelTask context.CancelFunc
		if t.TimeoutSeconds > 0 {
			taskCtx, cancelTask = context.WithTimeout(ctx, time.Duration(t.TimeoutSeconds)*time.Second)
		} else {
			taskCtx, cancelTask = context.WithCancel(ctx)
		}

		result := handler.Execute(task.TaskContext{
			ExecutionID: executionID,
			TaskID:      t.ID,
			Attempt:     attempt,
			Config:      t.Config,
			State:       state,
			Ctx:         taskCtx,
		})
		cancelTask()

		finishedAt := time.Now()

		if result.Error == nil {
			ts.Status = model.TaskSuccess
			ts.Output = result.Output
			ts.FinishedAt = &finishedAt
			state.MergeOutput(t.ID, result.Output)
			return
		}

		if taskCtx.Err() == context.DeadlineExceeded {
			reason := "timeout"
			ts.Status = model.TaskTimedOut
			errStr := fmt.Sprintf("task timed out after %ds", t.TimeoutSeconds)
			ts.Error = &errStr
			ts.CancellationReason = &reason
			ts.FinishedAt = &finishedAt
			return
		}

		if taskCtx.Err() == context.Canceled {
			reason := "user_request"
			ts.Status = model.TaskCancelled
			errStr := "task was cancelled"
			ts.Error = &errStr
			ts.CancellationReason = &reason
			ts.FinishedAt = &finishedAt
			return
		}

		// Regular failure — retry if budget remains
		if attempt < maxAttempts {
			backoff := fullJitterBackoff(baseBackoff, maxBackoff, attempt)
			select {
			case <-ctx.Done():
				reason := "user_request"
				ts.Status = model.TaskCancelled
				errStr := "task cancelled during retry backoff"
				ts.Error = &errStr
				ts.CancellationReason = &reason
				ts.FinishedAt = &finishedAt
				return
			case <-time.After(backoff):
			}
			continue
		}

		errStr := result.Error.Error()
		ts.Status = model.TaskFailed
		ts.Error = &errStr
		ts.FinishedAt = &finishedAt
	}
}

func (e *Executor) runApproval(
	ctx context.Context,
	executionID string,
	t *model.TaskDef,
	ts *model.TaskState,
) {
	ts.Status = model.TaskAwaitingApproval

	timeoutSecs := t.TimeoutSeconds
	if timeoutSecs <= 0 {
		timeoutSecs = 3600
	}

	timeoutAction := "reject"
	if action, ok := t.Config["timeout_action"].(string); ok && action != "" {
		timeoutAction = action
	}

	ch := e.approvalStore.Register(executionID, t.ID)
	defer e.approvalStore.Remove(executionID, t.ID)

	timer := time.NewTimer(time.Duration(timeoutSecs) * time.Second)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		reason := "user_request"
		ts.Status = model.TaskCancelled
		ts.CancellationReason = &reason
		finishedAt := time.Now()
		ts.FinishedAt = &finishedAt

	case approved := <-ch:
		finishedAt := time.Now()
		ts.FinishedAt = &finishedAt
		if approved {
			ts.Status = model.TaskSuccess
		} else {
			ts.Status = model.TaskFailed
			errStr := "approval rejected"
			ts.Error = &errStr
		}

	case <-timer.C:
		finishedAt := time.Now()
		ts.FinishedAt = &finishedAt
		switch timeoutAction {
		case "skip":
			ts.Status = model.TaskSkipped
		default:
			ts.Status = model.TaskFailed
			errStr := fmt.Sprintf("approval timed out after %ds", timeoutSecs)
			ts.Error = &errStr
		}
	}
}

func allDepsTerminal(deps []string, taskStates map[string]*model.TaskState) bool {
	for _, dep := range deps {
		switch taskStates[dep].Status {
		case model.TaskSuccess, model.TaskFailed, model.TaskTimedOut,
			model.TaskCancelled, model.TaskSkipped, model.TaskUpstreamFailure:
			// terminal — ok
		default:
			return false
		}
	}
	return true
}

func finalStatus(tasks map[string]*model.TaskState) model.ExecutionStatus {
	for _, ts := range tasks {
		switch ts.Status {
		case model.TaskCancelled, model.TaskTimedOut:
			return model.ExecutionStopped
		}
	}
	return model.ExecutionFinished
}

// fullJitterBackoff implements AWS full jitter: random(0, min(maxBackoff, base*2^attempt))
func fullJitterBackoff(base, max time.Duration, attempt int) time.Duration {
	cap := float64(base) * math.Pow(2, float64(attempt))
	if cap > float64(max) {
		cap = float64(max)
	}
	return time.Duration(rand.Float64() * cap)
}
