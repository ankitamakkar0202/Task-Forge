package store

import "sync"

const maxUserExecutions = 20

// UserExecutionIndex maintains a per-user ring buffer of the last 20 execution IDs.
// Entries are prepended (newest first) and capped at maxUserExecutions.
type UserExecutionIndex struct {
	mu    sync.RWMutex
	index map[string][]string
}

func NewUserExecutionIndex() *UserExecutionIndex {
	return &UserExecutionIndex{index: make(map[string][]string)}
}

func (u *UserExecutionIndex) Add(userID, executionID string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	existing := u.index[userID]
	updated := append([]string{executionID}, existing...)
	if len(updated) > maxUserExecutions {
		updated = updated[:maxUserExecutions]
	}
	u.index[userID] = updated
}

// Get returns the last up-to-20 execution IDs for the user, newest first.
func (u *UserExecutionIndex) Get(userID string) []string {
	u.mu.RLock()
	defer u.mu.RUnlock()
	ids := u.index[userID]
	if ids == nil {
		return []string{}
	}
	out := make([]string, len(ids))
	copy(out, ids)
	return out
}
