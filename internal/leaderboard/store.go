package leaderboard

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"sync"

	"github.com/redis/go-redis/v9"
)

const GlobalKey = "leaderboard:global"

type RedisStore struct {
	Client redis.UniversalClient
}

var _ Store = RedisStore{}

func (s RedisStore) Add(ctx context.Context, userID string, delta int) (int, error) {
	score, err := s.Client.ZIncrBy(ctx, GlobalKey, float64(delta), userID).Result()
	if err != nil {
		return 0, err
	}
	return points(score), nil
}

func (s RedisStore) Top(ctx context.Context, n int) ([]Score, error) {
	if n <= 0 {
		return nil, nil
	}
	zs, err := s.Client.ZRevRangeWithScores(ctx, GlobalKey, 0, int64(n-1)).Result()
	if err != nil {
		return nil, err
	}
	out := make([]Score, len(zs))
	for i, z := range zs {
		member, _ := z.Member.(string)
		out[i] = Score{UserID: member, Points: points(z.Score), Rank: i + 1}
	}
	return out, nil
}

func (s RedisStore) Position(ctx context.Context, userID string) (Score, bool, error) {
	var rank *redis.IntCmd
	var score *redis.FloatCmd
	_, err := s.Client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		rank = p.ZRevRank(ctx, GlobalKey, userID)
		score = p.ZScore(ctx, GlobalKey, userID)
		return nil
	})
	if errors.Is(err, redis.Nil) {
		return Score{}, false, nil
	}
	if err != nil {
		return Score{}, false, err
	}
	return Score{UserID: userID, Points: points(score.Val()), Rank: int(rank.Val()) + 1}, true, nil
}

func (s RedisStore) Remove(ctx context.Context, userIDs ...string) error {
	if len(userIDs) == 0 {
		return nil
	}
	members := make([]any, len(userIDs))
	for i, id := range userIDs {
		members[i] = id
	}
	return s.Client.ZRem(ctx, GlobalKey, members...).Err()
}

func (s RedisStore) Scores(ctx context.Context, userIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	vals, err := s.Client.ZMScore(ctx, GlobalKey, userIDs...).Result()
	if err != nil {
		return nil, err
	}
	for i, id := range userIDs {
		out[id] = points(vals[i])
	}
	return out, nil
}

func points(v float64) int { return int(math.Round(v)) }

type MemoryStore struct {
	mu     sync.Mutex
	scores map[string]int
}

var _ Store = (*MemoryStore)(nil)

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{scores: make(map[string]int)}
}

func (s *MemoryStore) Add(_ context.Context, userID string, delta int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scores[userID] += delta
	return s.scores[userID], nil
}

func (s *MemoryStore) Top(_ context.Context, n int) ([]Score, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ranked := s.ranked()
	if len(ranked) > n {
		ranked = ranked[:max(n, 0)]
	}
	return ranked, nil
}

func (s *MemoryStore) Position(_ context.Context, userID string) (Score, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.scores[userID]; !ok {
		return Score{}, false, nil
	}
	for _, sc := range s.ranked() {
		if sc.UserID == userID {
			return sc, true, nil
		}
	}
	return Score{}, false, nil
}

func (s *MemoryStore) Remove(_ context.Context, userIDs ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range userIDs {
		delete(s.scores, id)
	}
	return nil
}

func (s *MemoryStore) Scores(_ context.Context, userIDs []string) (map[string]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(userIDs))
	for _, id := range userIDs {
		out[id] = s.scores[id]
	}
	return out, nil
}

func (s *MemoryStore) ranked() []Score {
	out := make([]Score, 0, len(s.scores))
	for id, p := range s.scores {
		out = append(out, Score{UserID: id, Points: p})
	}
	slices.SortFunc(out, func(a, b Score) int {
		if c := cmp.Compare(b.Points, a.Points); c != 0 {
			return c
		}
		return cmp.Compare(b.UserID, a.UserID)
	})
	for i := range out {
		out[i].Rank = i + 1
	}
	return out
}
