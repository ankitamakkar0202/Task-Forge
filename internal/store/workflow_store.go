package store

import (
	"fmt"
	"sync"

	"github.com/ankitamakkar0202/TaskForge/internal/model"
)

type WorkflowStore interface {
	Save(def *model.WorkflowDef) error
	Get(id string) (*model.WorkflowDef, error)
	List() []*model.WorkflowDef
}

type InMemoryWorkflowStore struct {
	mu    sync.RWMutex
	items map[string]*model.WorkflowDef
}

func NewWorkflowStore() *InMemoryWorkflowStore {
	return &InMemoryWorkflowStore{items: make(map[string]*model.WorkflowDef)}
}

func (s *InMemoryWorkflowStore) Save(def *model.WorkflowDef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.items[def.ID]; exists {
		return fmt.Errorf("duplicate_workflow_id: workflow '%s' already exists", def.ID)
	}
	s.items[def.ID] = def
	return nil
}

func (s *InMemoryWorkflowStore) Get(id string) (*model.WorkflowDef, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	def, ok := s.items[id]
	if !ok {
		return nil, fmt.Errorf("workflow_not_found: workflow '%s' does not exist", id)
	}
	return def, nil
}

func (s *InMemoryWorkflowStore) List() []*model.WorkflowDef {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.WorkflowDef, 0, len(s.items))
	for _, v := range s.items {
		out = append(out, v)
	}
	return out
}
