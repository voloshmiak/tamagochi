package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/voloshmiak/tamagochi/internal/auth"
	"github.com/voloshmiak/tamagochi/internal/config"
	"github.com/voloshmiak/tamagochi/internal/leaderboard"
	"github.com/voloshmiak/tamagochi/internal/notify"
	"github.com/voloshmiak/tamagochi/internal/pets"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/pg"
	"github.com/voloshmiak/tamagochi/internal/platform/ratelimit"
	"github.com/voloshmiak/tamagochi/internal/platform/tx"
	"github.com/voloshmiak/tamagochi/internal/realtime"
	"github.com/voloshmiak/tamagochi/internal/social"
	"github.com/voloshmiak/tamagochi/internal/trade"
)

type storage struct {
	users         auth.UserRepository
	verifications auth.VerificationRepository
	resets        auth.PasswordResetRepository
	identities    auth.IdentityRepository
	refresh       auth.RefreshStore
	pets          pets.PetRepository
	inventory     pets.InventoryRepository
	subscriptions notify.SubscriptionStore
	preferences   notify.PreferenceStore
	friendships   social.Repository
	offers        trade.OfferRepository
	tradeKeys     trade.IdempotencyStore
	scores        leaderboard.Store
	counter       ratelimit.Counter
	broker        realtime.Broker
	tx            tx.Manager
	redis         redis.UniversalClient
	// checks — перевірки залежностей для /readyz (NFR-REL-01)
	checks []HealthCheck
}

type closerSink interface {
	addCloser(func() error)
}

func (a *App) addCloser(f func() error) { a.closers = append(a.closers, f) }

func openStorage(ctx context.Context, cfg config.Config, c clock.Clock, sink closerSink) (storage, error) {
	var st storage
	if cfg.DatabaseURL == "" {
		slog.WarnContext(ctx, "DATABASE_URL is not set: data is kept in memory and lost on restart")
		st.users = auth.NewMemoryUserRepository()
		st.verifications = auth.NewMemoryVerificationRepository()
		st.resets = auth.NewMemoryPasswordResetRepository()
		st.identities = auth.NewMemoryIdentityRepository()
		st.pets = pets.NewMemoryPetRepository()
		st.inventory = pets.NewMemoryInventoryRepository()
		st.subscriptions = notify.NewMemorySubscriptions()
		st.preferences = notify.NewMemoryPreferences()
		st.friendships = social.NewMemoryRepository()
		st.offers = trade.NewMemoryOfferRepository()
		st.tradeKeys = trade.NewMemoryIdempotencyStore()
		st.tx = &tx.Local{}
	} else {
		pool, err := pg.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			return st, err
		}
		sink.addCloser(func() error { pool.Close(); return nil })
		if cfg.MigrateOnStart {
			if err := pg.Migrate(ctx, pool); err != nil {
				return st, err
			}
		}
		st = postgresStorage(pool)
		st.checks = append(st.checks, HealthCheck{Name: "postgres", Check: pool.Ping})
	}

	if cfg.RedisURL == "" {
		slog.WarnContext(ctx, "REDIS_URL is not set: sessions, rate limits and pub/sub live in this process only")
		st.refresh = auth.NewMemoryRefreshStore(c)
		st.counter = ratelimit.NewMemory(c)
		st.broker = realtime.NewMemoryBroker()
		st.scores = leaderboard.NewMemoryStore()
		return st, nil
	}
	client, err := OpenRedis(ctx, cfg.RedisURL)
	if err != nil {
		return st, err
	}
	sink.addCloser(client.Close)
	st.redis = client
	st.checks = append(st.checks, HealthCheck{Name: "redis", Check: func(ctx context.Context) error {
		return client.Ping(ctx).Err()
	}})
	st.refresh = auth.RedisRefreshStore{Client: client, Clock: c}
	st.counter = ratelimit.Redis{Client: client}
	st.broker = realtime.RedisBroker{Client: client}
	st.scores = leaderboard.RedisStore{Client: client}
	return st, nil
}

func OpenRedis(ctx context.Context, url string) (*redis.Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("REDIS_URL: %w", err)
	}
	client := redis.NewClient(opts)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return client, nil
}

func postgresStorage(pool *pgxpool.Pool) storage {
	return storage{
		users:         auth.PgUserRepository{Pool: pool},
		verifications: auth.PgVerificationRepository{Pool: pool},
		resets:        auth.PgPasswordResetRepository{Pool: pool},
		identities:    auth.PgIdentityRepository{Pool: pool},
		pets:          pets.PgPetRepository{Pool: pool},
		inventory:     pets.PgInventoryRepository{Pool: pool},
		subscriptions: notify.PgSubscriptions{Pool: pool},
		preferences:   notify.PgPreferences{Pool: pool},
		friendships:   social.PgRepository{Pool: pool},
		offers:        trade.PgOfferRepository{Pool: pool},
		tradeKeys:     trade.PgIdempotencyStore{Pool: pool},
		tx:            pg.TxManager{Pool: pool},
	}
}
