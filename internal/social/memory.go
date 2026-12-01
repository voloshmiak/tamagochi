package social

import (
	"context"
	"sync"
)

type MemoryRepository struct {
	mu        sync.Mutex
	relations []Relation
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{}
}

func (r *MemoryRepository) Get(_ context.Context, a, b string) (Relation, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rel, ok := r.find(a, b)
	return rel, ok, nil
}

func (r *MemoryRepository) Create(_ context.Context, rel Relation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.find(rel.From, rel.To); ok {
		return ErrRequestExists
	}
	r.relations = append(r.relations, rel)
	return nil
}

// find шукає зв'язок пари в будь-якому напрямку; викликати під r.mu
func (r *MemoryRepository) find(a, b string) (Relation, bool) {
	for _, rel := range r.relations {
		if rel.From == a && rel.To == b || rel.From == b && rel.To == a {
			return rel, true
		}
	}
	return Relation{}, false
}
