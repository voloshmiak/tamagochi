package replica

import (
	"context"

	"github.com/voloshmiak/tamagochi/internal/brain"
)

const MaxRunes = 140

type Request struct {
	UserID   string
	PetName  string
	Reaction brain.Reaction
	Lang     string
}

type Prompt struct {
	System string
	User   string
}

type Completion struct {
	Text         string
	InputTokens  int
	OutputTokens int
}

type Provider interface {
	Generate(ctx context.Context, p Prompt) (Completion, error)
}

type Cache interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key, text string)
}

type Quota interface {
	Allow(ctx context.Context, userID string) bool
}

type Templates interface {
	Pick(req Request) string
}

type Source string

const (
	SourceCache    Source = "cache"
	SourceLLM      Source = "llm"
	SourceTemplate Source = "template"
)

type Result struct {
	Text   string `json:"text"`
	Source Source `json:"source"`
}

type Deps struct {
	Provider  Provider
	Cache     Cache
	Quota     Quota
	Templates Templates
}

type Service struct {
	d Deps
}

func NewService(d Deps) *Service {
	if d.Provider == nil {
		d.Provider = Unavailable{}
	}
	return &Service{d: d}
}

func (s *Service) Reply(ctx context.Context, req Request) (Result, error) {
	req.Lang = NormalizeLang(req.Lang)
	c, err := s.d.Provider.Generate(ctx, BuildPrompt(req))
	if err != nil {
		return Result{}, err
	}
	return Result{Text: c.Text, Source: SourceLLM}, nil
}
