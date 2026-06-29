package task

import "fmt"

// Registry maps task type strings to their Factory functions.
// The engine depends only on this registry — never on concrete task types.
type Registry struct {
	factories map[string]Factory
}

func NewRegistry() *Registry {
	return &Registry{factories: make(map[string]Factory)}
}

func (r *Registry) Register(taskType string, f Factory) {
	r.factories[taskType] = f
}

func (r *Registry) Has(taskType string) bool {
	_, ok := r.factories[taskType]
	return ok
}

func (r *Registry) Create(taskType string, config map[string]any) (Handler, error) {
	f, ok := r.factories[taskType]
	if !ok {
		return nil, fmt.Errorf("unknown task type: %s", taskType)
	}
	return f(config)
}
