package trade

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"
)

type MemoryOfferRepository struct {
	mu     sync.RWMutex
	offers map[string]*Offer
}

var _ OfferRepository = (*MemoryOfferRepository)(nil)

func NewMemoryOfferRepository() *MemoryOfferRepository {
	return &MemoryOfferRepository{offers: make(map[string]*Offer)}
}

func (r *MemoryOfferRepository) Create(_ context.Context, o *Offer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.offers[o.ID] = o.Clone()
	return nil
}

func (r *MemoryOfferRepository) ByIDForUpdate(_ context.Context, id string) (*Offer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	o, ok := r.offers[id]
	if !ok {
		return nil, ErrOfferNotFound
	}
	return o.Clone(), nil
}

func (r *MemoryOfferRepository) Save(_ context.Context, o *Offer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.offers[o.ID]; !ok {
		return ErrOfferNotFound
	}
	r.offers[o.ID] = o.Clone()
	return nil
}

func (r *MemoryOfferRepository) ListByUser(_ context.Context, user string) ([]*Offer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*Offer
	for _, o := range r.offers {
		if o.FromUser == user || o.ToUser == user {
			out = append(out, o.Clone())
		}
	}
	slices.SortFunc(out, func(a, b *Offer) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

func (r *MemoryOfferRepository) ListPendingExpired(_ context.Context, now time.Time) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var due []*Offer
	for _, o := range r.offers {
		if o.Status == StatusPending && o.IsExpired(now) {
			due = append(due, o)
		}
	}
	slices.SortFunc(due, func(a, b *Offer) int {
		if c := a.ExpiresAt.Compare(b.ExpiresAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	ids := make([]string, len(due))
	for i, o := range due {
		ids[i] = o.ID
	}
	return ids, nil
}
