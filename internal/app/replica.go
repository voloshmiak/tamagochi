package app

import (
	"context"

	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/config"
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

func newReplicaService(cfg config.Config) *replica.Service {
	return replica.NewService(replica.Deps{Provider: newLLMProvider(cfg.LLM)})
}

func CheckLLM(ctx context.Context, cfg config.Config, lang string) (replica.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, cfg.LLM.Timeout)
	defer cancel()
	svc := newReplicaService(cfg)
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
