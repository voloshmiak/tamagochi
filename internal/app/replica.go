package app

import (
	"context"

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

func CheckLLM(ctx context.Context, cfg config.Config, system, user string) (replica.Completion, error) {
	ctx, cancel := context.WithTimeout(ctx, cfg.LLM.Timeout)
	defer cancel()
	return newLLMProvider(cfg.LLM).Generate(ctx, replica.Prompt{System: system, User: user})
}
