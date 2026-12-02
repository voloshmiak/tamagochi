package replica

import (
	"context"
	"log/slog"
	"strings"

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
	Get(ctx context.Context, key string) (text string, variants int)
	Add(ctx context.Context, key, text string)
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
	Budget    Budget
	Prices    Prices
}

type Service struct {
	d Deps
}

func NewService(d Deps) *Service {
	if d.Provider == nil {
		d.Provider = Unavailable{}
	}
	if d.Templates == nil {
		d.Templates = DefaultTemplates
	}
	return &Service{d: d}
}

func (s *Service) Reply(ctx context.Context, req Request) (Result, error) {
	req.Lang = NormalizeLang(req.Lang)
	if err := ctx.Err(); err != nil {
		return s.template(ctx, req, err), nil
	}
	key := CacheKey(req)
	cached, variants := s.cached(ctx, key)
	fromCache := Result{Text: fillName(cached, req.PetName), Source: SourceCache}
	if variants >= CacheVariants {
		return fromCache, nil
	}
	if s.d.Quota != nil && !s.d.Quota.Allow(ctx, req.UserID) {
		return s.fallback(ctx, req, fromCache, variants, ErrQuotaExceeded), nil
	}
	if s.d.Budget != nil && Exhausted(ctx, s.d.Budget) {
		return s.fallback(ctx, req, fromCache, variants, ErrBudgetExceeded), nil
	}
	c, err := s.d.Provider.Generate(ctx, BuildPrompt(PromptInputOf(req)))
	s.spend(ctx, c)
	if err != nil {
		return s.fallback(ctx, req, fromCache, variants, err), nil
	}
	text, err := Validate(c.Text, req.Lang, req.PetName)
	if err != nil {
		return s.template(ctx, req, err), nil
	}
	if shared, ok := hideName(text, req.PetName); ok && s.d.Cache != nil {
		s.d.Cache.Add(ctx, key, shared)
	}
	return Result{Text: text, Source: SourceLLM}, nil
}

func (s *Service) fallback(ctx context.Context, req Request, fromCache Result, variants int, reason error) Result {
	if variants > 0 {
		slog.InfoContext(ctx, "replica from cache instead of llm", "event", req.Reaction.Event, "reason", reason)
		return fromCache
	}
	return s.template(ctx, req, reason)
}

func (s *Service) template(ctx context.Context, req Request, reason error) Result {
	slog.InfoContext(ctx, "replica from template instead of llm", "event", req.Reaction.Event, "reason", reason)
	return Result{Text: s.d.Templates.Pick(req), Source: SourceTemplate}
}

func (s *Service) spend(ctx context.Context, c Completion) {
	if s.d.Budget == nil {
		return
	}
	cost := s.d.Prices.Cost(c)
	before := s.d.Budget.Spent(ctx)
	s.d.Budget.Spend(ctx, cost)
	if limit := s.d.Budget.Limit(); before < limit && before+cost >= limit {
		slog.WarnContext(ctx, "monthly llm budget exhausted, switching to template lines", "limit_usd", limit)
	}
}

func (s *Service) Budget() Budget { return s.d.Budget }

func (s *Service) cached(ctx context.Context, key string) (string, int) {
	if s.d.Cache == nil {
		return "", 0
	}
	return s.d.Cache.Get(ctx, key)
}

func CacheKey(req Request) string {
	return "replica:cache:" + PromptVersion + ":" + NormalizeLang(req.Lang) + ":" + string(req.Reaction.Event) + ":" + string(req.Reaction.Trait)
}

const namePlaceholder = "{name}"

func hideName(text, name string) (string, bool) {
	if name == "" {
		return text, true
	}
	shared := strings.ReplaceAll(text, name, namePlaceholder)
	return shared, !strings.Contains(strings.ToLower(shared), nameStem(name))
}

func nameStem(name string) string {
	r := []rune(strings.ToLower(name))
	return string(r[:max(min(3, len(r)), len(r)-2)])
}

func fillName(text, name string) string {
	return strings.ReplaceAll(text, namePlaceholder, name)
}
