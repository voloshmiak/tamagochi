package replica

import (
	"context"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/voloshmiak/tamagochi/internal/platform/clock"
)

const (
	CacheVariants = 5
	CacheTTL      = 7 * 24 * time.Hour
	QuotaTTL      = 48 * time.Hour
)

type RedisCache struct {
	Client redis.UniversalClient
}

var _ Cache = RedisCache{}

func (c RedisCache) Get(ctx context.Context, key string) (string, int) {
	var n *redis.IntCmd
	var text *redis.StringCmd
	_, err := c.Client.Pipelined(ctx, func(p redis.Pipeliner) error {
		n = p.SCard(ctx, key)
		text = p.SRandMember(ctx, key)
		return nil
	})
	if err != nil && err != redis.Nil {
		return "", 0
	}
	return text.Val(), int(n.Val())
}

func (c RedisCache) Add(ctx context.Context, key, text string) {
	_, _ = c.Client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.SAdd(ctx, key, text)
		p.Expire(ctx, key, CacheTTL)
		return nil
	})
}

type RedisQuota struct {
	Client redis.UniversalClient
	Clock  clock.Clock
	Limit  int
}

var _ Quota = RedisQuota{}

func (q RedisQuota) Allow(ctx context.Context, userID string) bool {
	key := quotaKey(userID, q.Clock.Now())
	var n *redis.IntCmd
	_, err := q.Client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		n = p.Incr(ctx, key)
		p.Expire(ctx, key, QuotaTTL)
		return nil
	})
	return err == nil && n.Val() <= int64(q.Limit)
}

func quotaKey(userID string, now time.Time) string {
	return "replica:quota:" + userID + ":" + now.UTC().Format("20060102")
}

type MemoryCache struct {
	mu   sync.Mutex
	sets map[string][]string
}

var _ Cache = (*MemoryCache)(nil)

func NewMemoryCache() *MemoryCache { return &MemoryCache{sets: make(map[string][]string)} }

func (c *MemoryCache) Get(_ context.Context, key string) (string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	set := c.sets[key]
	if len(set) == 0 {
		return "", 0
	}
	return set[rand.IntN(len(set))], len(set)
}

func (c *MemoryCache) Add(_ context.Context, key, text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range c.sets[key] {
		if t == text {
			return
		}
	}
	c.sets[key] = append(c.sets[key], text)
}

type MemoryQuota struct {
	Clock clock.Clock
	Limit int

	mu    sync.Mutex
	calls map[string]int
}

var _ Quota = (*MemoryQuota)(nil)

func NewMemoryQuota(c clock.Clock, limit int) *MemoryQuota {
	return &MemoryQuota{Clock: c, Limit: limit, calls: make(map[string]int)}
}

func (q *MemoryQuota) Allow(_ context.Context, userID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	key := quotaKey(userID, q.Clock.Now())
	q.calls[key]++
	return q.calls[key] <= q.Limit
}
