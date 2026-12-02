package app

import (
	"context"

	"github.com/redis/go-redis/v9"

	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/config"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/replica"
)

func newLLMProvider(cfg config.LLM) replica.Provider {
	opts := replica.ProviderOptions{APIKey: cfg.APIKey, Model: cfg.Model, BaseURL: cfg.BaseURL, Timeout: cfg.Timeout}
	switch cfg.Provider {
	case config.LLMClaude:
		return replica.NewClaudeProvider(opts)
	case config.LLMLocal:
		return replica.NewLocalProvider(opts)
	}
	return replica.Unavailable{}
}

func newReplicaService(cfg config.Config, rdb redis.UniversalClient, c clock.Clock) *replica.Service {
	d := replica.Deps{
		Provider: newLLMProvider(cfg.LLM),
		Prices:   replica.Prices{InputPerMTok: cfg.LLM.PriceInputPerMTok, OutputPerMTok: cfg.LLM.PriceOutputPerMTok},
	}
	if rdb != nil {
		d.Cache = replica.RedisCache{Client: rdb}
		d.Quota = replica.RedisQuota{Client: rdb, Clock: c, Limit: cfg.LLM.DailyLimit}
		d.Budget = replica.RedisBudget{Client: rdb, Clock: c, LimitUSD: cfg.LLM.MonthlyBudgetUSD}
	} else {
		d.Cache = replica.NewMemoryCache()
		d.Quota = replica.NewMemoryQuota(c, cfg.LLM.DailyLimit)
		d.Budget = replica.NewMemoryBudget(c, cfg.LLM.MonthlyBudgetUSD)
	}
	return replica.NewService(d)
}

func CheckLLM(ctx context.Context, cfg config.Config, lang string) (replica.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, cfg.LLM.Timeout)
	defer cancel()
	svc := replica.NewService(replica.Deps{Provider: newLLMProvider(cfg.LLM)})
	return svc.Reply(ctx, replica.Request{
		PetName: "Мурчик",
		Lang:    lang,
		Reaction: brain.Reaction{
			Event:    brain.EventPlay,
			Emotion:  brain.EmotionHappy,
			Behavior: brain.BehaviorEat,
			Trait:    brain.TraitGlutton,
		},
	})
}
