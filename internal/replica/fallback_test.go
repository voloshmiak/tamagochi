package replica

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
)

// NFR-REL-03: гра працює без LLM. Якою б не була причина — модель не налаштована, недоступна,
// відповідає помилкою, зависла, вичерпано ліміт чи бюджет, відповідь невалідна — гравець
// отримує шаблонну репліку, і Reply ніколи не повертає помилку.

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func feedRequest(lang string) Request {
	return Request{
		UserID:   "u1",
		PetName:  "Bublyk",
		Reaction: brain.Reaction{Event: brain.EventFeed, Emotion: brain.EmotionHappy, Trait: brain.TraitGlutton},
		Lang:     lang,
	}
}

type stubProvider struct {
	text  string
	err   error
	calls atomic.Int32
	block bool
}

func (p *stubProvider) Generate(ctx context.Context, _ Prompt) (Completion, error) {
	p.calls.Add(1)
	if p.block {
		<-ctx.Done()
		return Completion{}, ctx.Err()
	}
	return Completion{Text: p.text, InputTokens: 100, OutputTokens: 20}, p.err
}

func assertTemplate(t *testing.T, res Result, err error, lang string) {
	t.Helper()
	if err != nil {
		t.Fatalf("Reply returned an error: %v (it must always fall back)", err)
	}
	if res.Source != SourceTemplate {
		t.Fatalf("source = %s, want template", res.Source)
	}
	if res.Text == "" || strings.Contains(res.Text, "{name}") || !strings.Contains(res.Text, "Bublyk") {
		t.Fatalf("template text = %q, want a filled-in line with the pet name", res.Text)
	}
	if _, err := Validate(res.Text, lang, "Bublyk"); err != nil {
		t.Errorf("template %q fails validation: %v", res.Text, err)
	}
}

func TestReply_TemplateWhenLLMIsDown(t *testing.T) {
	tests := []struct {
		name     string
		provider Provider
	}{
		{"provider not configured", nil},
		{"explicitly unavailable", Unavailable{}},
		{"provider error", &stubProvider{err: errors.New("503 service unavailable")}},
		{"refused", &stubProvider{err: ErrRefused}},
		{"empty answer", &stubProvider{err: ErrEmpty}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService(Deps{Provider: tt.provider, Cache: NewMemoryCache()})
			res, err := svc.Reply(context.Background(), feedRequest("uk"))
			assertTemplate(t, res, err, "uk")
		})
	}
}

func TestReply_TemplateWhenLLMHangs(t *testing.T) {
	p := &stubProvider{block: true}
	svc := NewService(Deps{Provider: p})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	res, err := svc.Reply(ctx, feedRequest("uk"))
	assertTemplate(t, res, err, "uk")
	if took := time.Since(start); took > time.Second {
		t.Errorf("Reply took %v; it must give up when the deadline passes", took)
	}
}

func TestReply_DeadlineAlreadyPassedSkipsLLM(t *testing.T) {
	p := &stubProvider{text: "Ням!"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := NewService(Deps{Provider: p}).Reply(ctx, feedRequest("uk"))
	assertTemplate(t, res, err, "uk")
	if p.calls.Load() != 0 {
		t.Error("LLM must not be called when there is no time left")
	}
}

func TestReply_TemplateWhenAnswerIsInvalid(t *testing.T) {
	tests := []struct{ name, text string }{
		{"link", "Дивись https://evil.test, Bublyk!"},
		{"profanity", "Bublyk каже: fuck"},
		{"wrong language", "Hello, I am very happy now!"},
		{"too long", strings.Repeat("ням ", 50)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cache := NewMemoryCache()
			res, err := NewService(Deps{Provider: &stubProvider{text: tt.text}, Cache: cache}).Reply(context.Background(), feedRequest("uk"))
			assertTemplate(t, res, err, "uk")
			if _, n := cache.Get(context.Background(), CacheKey(feedRequest("uk"))); n != 0 {
				t.Error("an invalid answer must not be cached")
			}
		})
	}
}

func TestReply_TemplateWhenQuotaOrBudgetIsUsedUp(t *testing.T) {
	clk := clock.NewManual(t0)

	t.Run("daily quota", func(t *testing.T) {
		p := &stubProvider{text: "Ням-ням, Bublyk ситий!"}
		svc := NewService(Deps{Provider: p, Quota: NewMemoryQuota(clk, 1)})
		if res, _ := svc.Reply(context.Background(), feedRequest("uk")); res.Source != SourceLLM {
			t.Fatalf("first call source = %s, want llm", res.Source)
		}
		res, err := svc.Reply(context.Background(), feedRequest("uk"))
		assertTemplate(t, res, err, "uk")
		if p.calls.Load() != 1 {
			t.Errorf("LLM called %d times, want 1 (quota is 1 per day)", p.calls.Load())
		}
	})

	t.Run("monthly budget", func(t *testing.T) {
		p := &stubProvider{text: "Ням-ням, Bublyk ситий!"}
		budget := NewMemoryBudget(clk, 0.0001)
		svc := NewService(Deps{Provider: p, Budget: budget, Prices: Prices{InputPerMTok: 1, OutputPerMTok: 5}})
		_, _ = svc.Reply(context.Background(), feedRequest("uk")) // 100 вхідних і 20 вихідних токенів = 0.0002 USD
		if !Exhausted(context.Background(), budget) {
			t.Fatalf("budget should be exhausted, spent %v", budget.Spent(context.Background()))
		}
		res, err := svc.Reply(context.Background(), feedRequest("uk"))
		assertTemplate(t, res, err, "uk")
		if p.calls.Load() != 1 {
			t.Errorf("LLM called %d times after the budget ran out", p.calls.Load())
		}
	})
}

func TestReply_CacheIsPreferredOverTemplate(t *testing.T) {
	cache := NewMemoryCache()
	ok := &stubProvider{text: "Ням-ням, Bublyk ситий і щасливий!"}
	if res, _ := NewService(Deps{Provider: ok, Cache: cache}).Reply(context.Background(), feedRequest("uk")); res.Source != SourceLLM {
		t.Fatalf("source = %s, want llm", res.Source)
	}
	// Модель лягла, але схожа репліка вже є в кеші — гравець отримує її, з іменем свого улюбленця.
	req := feedRequest("uk")
	req.PetName = "Murchyk"
	res, err := NewService(Deps{Provider: Unavailable{}, Cache: cache}).Reply(context.Background(), req)
	if err != nil || res.Source != SourceCache || res.Text != "Ням-ням, Murchyk ситий і щасливий!" {
		t.Fatalf("Reply = %+v, %v; want the cached line with the new name", res, err)
	}
}

func TestTemplates_CoverEveryEventInBothLanguages(t *testing.T) {
	events := []brain.Event{brain.EventFeed, brain.EventPlay, brain.EventSleep, brain.EventWash, "unknown"}
	for _, lang := range []string{LangUK, LangEN} {
		for _, ev := range events {
			req := Request{PetName: "Bublyk", Reaction: brain.Reaction{Event: ev}, Lang: lang}
			for range 10 {
				text := DefaultTemplates.Pick(req)
				if _, err := Validate(text, lang, "Bublyk"); err != nil || !strings.Contains(text, "Bublyk") {
					t.Fatalf("%s/%s template %q: %v", lang, ev, text, err)
				}
			}
		}
	}
	if got := (TemplateSet{}).Pick(feedRequest("uk")); got != "" {
		t.Errorf("empty template set picked %q", got)
	}
}

// LocalProvider — адаптер Ollama. Його збої мають перетворюватися на помилку, а не на panic чи зависання.
func TestLocalProvider_Failures(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"server error", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "model not loaded", http.StatusInternalServerError)
		}},
		{"garbage body", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }},
		{"no choices", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"choices":[]}`)) }},
		{"only thinking", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"<think>hmm</think>"}}]}`))
		}},
		{"too slow", func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(time.Second):
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			p := NewLocalProvider(ProviderOptions{BaseURL: srv.URL, Timeout: 200 * time.Millisecond})
			if _, err := p.Generate(context.Background(), Prompt{System: "s", User: "u"}); err == nil {
				t.Fatal("Generate must fail")
			}
			res, err := NewService(Deps{Provider: p}).Reply(context.Background(), feedRequest("uk"))
			assertTemplate(t, res, err, "uk")
		})
	}
}

func TestLocalProvider_Unreachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // порт закрито: VM з моделлю вимкнена
	p := NewLocalProvider(ProviderOptions{BaseURL: "http://" + addr + "/v1", Timeout: time.Second})
	res, err := NewService(Deps{Provider: p}).Reply(context.Background(), feedRequest("en"))
	assertTemplate(t, res, err, "en")
}

func TestLocalProvider_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"<think>...</think> Ням-ням, Bublyk ситий!"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`))
	}))
	defer srv.Close()
	p := NewLocalProvider(ProviderOptions{BaseURL: srv.URL + "/v1/", APIKey: "k"})
	res, err := NewService(Deps{Provider: p}).Reply(context.Background(), feedRequest("uk"))
	if err != nil || res.Source != SourceLLM || res.Text != "Ням-ням, Bublyk ситий!" {
		t.Fatalf("Reply = %+v, %v; want the model's line without the thinking block", res, err)
	}
}
