package store

import (
	"fmt"
	"sync"
)

// ApprovalStore holds channels for pending approval tasks.
// The executor registers a channel when a task enters AwaitingApproval.
// The API sends to that channel when an approval is resolved.
type ApprovalStore struct {
	mu       sync.Mutex
	channels map[string]chan bool
}

func NewApprovalStore() *ApprovalStore {
	return &ApprovalStore{channels: make(map[string]chan bool)}
}

func approvalKey(execID, taskID string) string {
	return execID + ":" + taskID
}

// Register creates and stores a channel for the given execution+task pair.
// The executor blocks on this channel waiting for approval.
func (s *ApprovalStore) Register(execID, taskID string) chan bool {
	ch := make(chan bool, 1)
	s.mu.Lock()
	s.channels[approvalKey(execID, taskID)] = ch
	s.mu.Unlock()
	return ch
}

// Resolve sends the approval decision to the waiting executor goroutine.
func (s *ApprovalStore) Resolve(execID, taskID string, approved bool) error {
	s.mu.Lock()
	ch, ok := s.channels[approvalKey(execID, taskID)]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("no pending approval for execution '%s' task '%s'", execID, taskID)
	}
	ch <- approved
	return nil
}

// Remove cleans up the channel after the executor has consumed the decision.
func (s *ApprovalStore) Remove(execID, taskID string) {
	s.mu.Lock()
	delete(s.channels, approvalKey(execID, taskID))
	s.mu.Unlock()
}

// Has returns true if a pending approval channel exists for the given pair.
func (s *ApprovalStore) Has(execID, taskID string) bool {
	s.mu.Lock()
	_, ok := s.channels[approvalKey(execID, taskID)]
	s.mu.Unlock()
	return ok
}
