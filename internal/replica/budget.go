package replica

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/voloshmiak/tamagochi/internal/platform/clock"
)

const (
	SpendTTL      = 62 * 24 * time.Hour
	microsPerUSD  = 1_000_000
	tokensPerMTok = 1_000_000
)

type Prices struct {
	InputPerMTok  float64
	OutputPerMTok float64
}

func (p Prices) Cost(c Completion) float64 {
	return (float64(c.InputTokens)*p.InputPerMTok + float64(c.OutputTokens)*p.OutputPerMTok) / tokensPerMTok
}

type Budget interface {
	Spend(ctx context.Context, usd float64)
	Spent(ctx context.Context) float64
	Limit() float64
}

func Exhausted(ctx context.Context, b Budget) bool {
	return b.Spent(ctx) >= b.Limit()
}

func spendKey(now time.Time) string {
	return "replica:spend:" + now.UTC().Format("200601")
}

func toMicros(usd float64) int64 { return int64(math.Ceil(usd * microsPerUSD)) }

type RedisBudget struct {
	Client   redis.UniversalClient
	Clock    clock.Clock
	LimitUSD float64
}

var _ Budget = RedisBudget{}

func (b RedisBudget) Spend(ctx context.Context, usd float64) {
	if usd <= 0 {
		return
	}
	key := spendKey(b.Clock.Now())
	_, _ = b.Client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.IncrBy(ctx, key, toMicros(usd))
		p.Expire(ctx, key, SpendTTL)
		return nil
	})
}

func (b RedisBudget) Spent(ctx context.Context) float64 {
	v, err := b.Client.Get(ctx, spendKey(b.Clock.Now())).Result()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return float64(n) / microsPerUSD
}

func (b RedisBudget) Limit() float64 { return b.LimitUSD }

type MemoryBudget struct {
	Clock    clock.Clock
	LimitUSD float64

	mu     sync.Mutex
	month  string
	micros int64
}

var _ Budget = (*MemoryBudget)(nil)

func NewMemoryBudget(c clock.Clock, limit float64) *MemoryBudget {
	return &MemoryBudget{Clock: c, LimitUSD: limit}
}

func (b *MemoryBudget) Spend(_ context.Context, usd float64) {
	if usd <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.roll()
	b.micros += toMicros(usd)
}

func (b *MemoryBudget) Spent(context.Context) float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.roll()
	return float64(b.micros) / microsPerUSD
}

func (b *MemoryBudget) Limit() float64 { return b.LimitUSD }

func (b *MemoryBudget) roll() {
	if m := spendKey(b.Clock.Now()); m != b.month {
		b.month, b.micros = m, 0
	}
}

func WriteBudgetMetrics(ctx context.Context, w io.Writer, b Budget) error {
	_, err := fmt.Fprintf(w,
		"# TYPE pet_engine_llm_spend_usd gauge\npet_engine_llm_spend_usd %g\n# TYPE pet_engine_llm_budget_usd gauge\npet_engine_llm_budget_usd %g\n",
		b.Spent(ctx), b.Limit())
	return err
}
