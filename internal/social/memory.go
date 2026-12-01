package social

import (
	"context"
	"sort"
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

func (r *MemoryRepository) Incoming(_ context.Context, user string) ([]Relation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Relation
	for _, rel := range r.relations {
		if rel.To == user && rel.Status == StatusPending {
			out = append(out, rel)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *MemoryRepository) AcceptRequest(_ context.Context, from, to string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.pendingIndex(from, to)
	if i < 0 {
		return false, nil
	}
	r.relations[i].Status = StatusAccepted
	return true, nil
}

func (r *MemoryRepository) DeleteRequest(_ context.Context, from, to string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.pendingIndex(from, to)
	if i < 0 {
		return false, nil
	}
	r.relations = append(r.relations[:i], r.relations[i+1:]...)
	return true, nil
}

func (r *MemoryRepository) FriendIDs(_ context.Context, user string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for _, rel := range r.relations {
		if rel.Status != StatusAccepted {
			continue
		}
		switch user {
		case rel.From:
			ids = append(ids, rel.To)
		case rel.To:
			ids = append(ids, rel.From)
		}
	}
	return ids, nil
}

// pendingIndex шукає очікуваний запит саме в напрямку from → to; викликати під r.mu
func (r *MemoryRepository) pendingIndex(from, to string) int {
	for i, rel := range r.relations {
		if rel.From == from && rel.To == to && rel.Status == StatusPending {
			return i
		}
	}
	return -1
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
