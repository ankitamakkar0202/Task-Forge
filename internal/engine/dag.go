package engine

import (
	"fmt"
	"strings"

	"github.com/ankitamakkar0202/TaskForge/internal/model"
	"github.com/ankitamakkar0202/TaskForge/internal/task"
)

// ValidationError holds one or more actionable validation messages.
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	return strings.Join(e.Errors, "; ")
}

// ValidateWorkflow runs all validation in order:
// 1. Duplicate task IDs
// 2. Unknown task types
// 3. Dangling dependency references
// 4. Cycle detection
// Returns nil if the workflow is valid, *ValidationError otherwise.
func ValidateWorkflow(def *model.WorkflowDef, registry *task.Registry) error {
	ve := &ValidationError{}

	taskIDs := make(map[string]struct{}, len(def.Tasks))
	for _, t := range def.Tasks {
		if _, exists := taskIDs[t.ID]; exists {
			ve.Errors = append(ve.Errors, fmt.Sprintf("duplicate task id '%s'", t.ID))
		}
		taskIDs[t.ID] = struct{}{}
	}

	for _, t := range def.Tasks {
		// "approval" is handled directly by the executor, not via registry
		if t.Type != "approval" && !registry.Has(t.Type) {
			ve.Errors = append(ve.Errors, fmt.Sprintf("task '%s' has unknown type '%s'", t.ID, t.Type))
		}
		for _, dep := range t.DependsOn {
			if _, ok := taskIDs[dep]; !ok {
				ve.Errors = append(ve.Errors,
					fmt.Sprintf("task '%s' references unknown dependency '%s'", t.ID, dep))
			}
		}
	}

	if len(ve.Errors) > 0 {
		return ve
	}

	if err := detectCycles(def); err != nil {
		return err
	}

	return nil
}

type color int

const (
	white color = iota
	gray
	black
)

func detectCycles(def *model.WorkflowDef) error {
	adj := make(map[string][]string, len(def.Tasks))
	for _, t := range def.Tasks {
		adj[t.ID] = t.DependsOn
	}

	colors := make(map[string]color, len(def.Tasks))
	var path []string

	var visit func(id string) error
	visit = func(id string) error {
		colors[id] = gray
		path = append(path, id)

		for _, dep := range adj[id] {
			switch colors[dep] {
			case gray:
				// Reconstruct full cycle path
				cycleStart := 0
				for i, p := range path {
					if p == dep {
						cycleStart = i
						break
					}
				}
				cycle := append(path[cycleStart:], dep)
				return fmt.Errorf("cycle detected: %s", strings.Join(cycle, " → "))
			case white:
				if err := visit(dep); err != nil {
					return err
				}
			}
		}

		path = path[:len(path)-1]
		colors[id] = black
		return nil
	}

	for id := range adj {
		if colors[id] == white {
			if err := visit(id); err != nil {
				return &ValidationError{Errors: []string{err.Error()}}
			}
		}
	}

	return nil
}

// TopologicalOrder returns task IDs in dependency-first order.
func TopologicalOrder(def *model.WorkflowDef) []string {
	adj := make(map[string][]string, len(def.Tasks))
	for _, t := range def.Tasks {
		adj[t.ID] = t.DependsOn
	}

	visited := make(map[string]bool)
	var order []string

	var visit func(id string)
	visit = func(id string) {
		if visited[id] {
			return
		}
		visited[id] = true
		for _, dep := range adj[id] {
			visit(dep)
		}
		order = append(order, id)
	}

	for _, t := range def.Tasks {
		visit(t.ID)
	}

	return order
}
