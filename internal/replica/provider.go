package replica

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUnavailable    = errors.New("llm provider is not configured")
	ErrRefused        = errors.New("llm refused to answer")
	ErrEmpty          = errors.New("llm returned no text")
	ErrQuotaExceeded  = errors.New("daily llm quota exceeded")
	ErrBudgetExceeded = errors.New("monthly llm budget exhausted")
)

const MaxOutputTokens = 256

type ProviderOptions struct {
	APIKey  string
	Model   string
	BaseURL string
	Timeout time.Duration
}

type Unavailable struct{}

func (Unavailable) Generate(context.Context, Prompt) (Completion, error) {
	return Completion{}, ErrUnavailable
}
