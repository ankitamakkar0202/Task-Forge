package store

import (
	"fmt"
	"sync"

	"github.com/ankitamakkar0202/TaskForge/internal/model"
)

type InMemoryExecutionStore struct {
	mu    sync.RWMutex
	items map[string]*model.ExecutionState
}

func NewExecutionStore() *InMemoryExecutionStore {
	return &InMemoryExecutionStore{items: make(map[string]*model.ExecutionState)}
}

func (s *InMemoryExecutionStore) Save(exec *model.ExecutionState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[exec.ExecutionID] = exec
	return nil
}

func (s *InMemoryExecutionStore) Get(id string) (*model.ExecutionState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	exec, ok := s.items[id]
	if !ok {
		return nil, fmt.Errorf("execution_not_found: execution '%s' does not exist", id)
	}
	return exec, nil
}

func (s *InMemoryExecutionStore) Update(exec *model.ExecutionState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[exec.ExecutionID] = exec
	return nil
}
