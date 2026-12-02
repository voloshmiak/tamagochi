package trade

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voloshmiak/tamagochi/internal/platform/pg"
	"github.com/voloshmiak/tamagochi/internal/platform/pg/pgdb"
	"github.com/voloshmiak/tamagochi/internal/platform/tx"
)

type PgIdempotencyStore struct {
	Pool *pgxpool.Pool
}

var _ IdempotencyStore = PgIdempotencyStore{}

func (s PgIdempotencyStore) Claim(ctx context.Context, user, key, offerID string, now time.Time) (string, bool, error) {
	q := pg.Queries(ctx, s.Pool)
	n, err := q.ClaimTradeIdempotencyKey(ctx, pgdb.ClaimTradeIdempotencyKeyParams{
		UserID: user, Key: key, OfferID: offerID, CreatedAt: now,
	})
	if err != nil {
		return "", false, fmt.Errorf("claim idempotency key: %w", err)
	}
	if n == 1 {
		return offerID, true, nil
	}
	stored, err := q.TradeIdempotencyKeyOffer(ctx, pgdb.TradeIdempotencyKeyOfferParams{UserID: user, Key: key})
	if err != nil {
		return "", false, fmt.Errorf("load idempotency key: %w", err)
	}
	return stored, false, nil
}

type MemoryIdempotencyStore struct {
	mu   sync.Mutex
	keys map[[2]string]string
}

var _ IdempotencyStore = (*MemoryIdempotencyStore)(nil)

func NewMemoryIdempotencyStore() *MemoryIdempotencyStore {
	return &MemoryIdempotencyStore{keys: make(map[[2]string]string)}
}

func (s *MemoryIdempotencyStore) Claim(ctx context.Context, user, key, offerID string, _ time.Time) (string, bool, error) {
	id := [2]string{user, key}
	s.mu.Lock()
	stored, ok := s.keys[id]
	s.mu.Unlock()
	if ok {
		return stored, false, nil
	}
	tx.AfterCommit(ctx, func(context.Context) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ok := s.keys[id]; !ok {
			s.keys[id] = offerID
		}
	})
	return offerID, true, nil
}
