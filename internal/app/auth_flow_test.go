package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/config"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
)

// Наскрізні тести FR-AUTH-01 і FR-AUTH-03 через повністю зібраний API у режимі без БД:
// справжній роутер, валідація запитів за api/openapi.yaml, CSRF-захист, rate limit
// і middleware автентифікації — так само, як запит іде від браузера через Caddy.

// linkCatcher перехоплює посилання з листа підтвердження (без SMTP LogMailer пише його в лог)
// і запам'ятовує повідомлення логу разом з атрибутом task — так тести бачать, що зробив воркер.
type linkCatcher struct {
	mu       sync.Mutex
	links    []string
	messages []string
}

func (c *linkCatcher) Enabled(context.Context, slog.Level) bool { return true }
func (c *linkCatcher) WithAttrs([]slog.Attr) slog.Handler       { return c }
func (c *linkCatcher) WithGroup(string) slog.Handler            { return c }
func (c *linkCatcher) Handle(_ context.Context, r slog.Record) error {
	msg := r.Message
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "link":
			c.mu.Lock()
			c.links = append(c.links, a.Value.String())
			c.mu.Unlock()
		case "task", "source":
			msg += " " + a.Key + "=" + a.Value.String()
		}
		return true
	})
	c.mu.Lock()
	c.messages = append(c.messages, msg)
	c.mu.Unlock()
	return nil
}

// waitFor чекає, поки в лозі з'явиться повідомлення, що містить усі частини.
func (c *linkCatcher) waitFor(t *testing.T, within time.Duration, parts ...string) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		for _, m := range c.messages {
			ok := true
			for _, p := range parts {
				ok = ok && strings.Contains(m, p)
			}
			if ok {
				c.mu.Unlock()
				return
			}
		}
		c.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no log line with %q within %v", parts, within)
}

func (c *linkCatcher) last(t *testing.T) string {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.links) == 0 {
		t.Fatal("no verification link was logged")
	}
	return c.links[len(c.links)-1]
}

type apiClient struct {
	t    *testing.T
	base string
	http *http.Client
}

func newAPI(t *testing.T) (*apiClient, *clock.Manual, *linkCatcher) {
	t.Helper()
	return newAPIWith(t, nil)
}

// newAPIWith дозволяє змінити конфігурацію, наприклад указати недоступну LLM.
func newAPIWith(t *testing.T, configure func(*config.Config)) (*apiClient, *clock.Manual, *linkCatcher) {
	t.Helper()
	catcher := &linkCatcher{}
	prev := slog.Default()
	slog.SetDefault(slog.New(catcher))
	t.Cleanup(func() { slog.SetDefault(prev) })

	// Годинник стартує з реального часу: cookie jar клієнта перевіряє термін дії cookie за ним.
	clk := clock.NewManual(time.Now().UTC().Truncate(time.Second))
	cfg := config.Config{
		Env:                "dev",
		JWTSecret:          "test-secret",
		AccessTTL:          15 * time.Minute,
		RefreshTTL:         30 * 24 * time.Hour,
		BrainSeed:          42,
		PublicURL:          "http://app.test",
		RateLimitPerMinute: 1000,
		LLM:                config.LLM{Provider: config.LLMNone},
	}
	if configure != nil {
		configure(&cfg)
	}
	a, err := New(context.Background(), cfg, clk)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	srv := httptest.NewServer(a.Handler)
	t.Cleanup(func() {
		srv.Close()
		_ = a.Close()
	})
	jar, _ := cookiejar.New(nil)
	client := srv.Client()
	client.Jar = jar
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &apiClient{t: t, base: srv.URL, http: client}, clk, catcher
}

// session — ще один гравець (окремий браузер з власними cookie) на тому самому сервері.
func (c *apiClient) session() *apiClient {
	jar, _ := cookiejar.New(nil)
	client := *c.http
	client.Jar = jar
	return &apiClient{t: c.t, base: c.base, http: &client}
}

type response struct {
	status int
	header http.Header
	body   map[string]any
	raw    string
}

func (c *apiClient) send(method, path, body string, headers ...string) response {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, bytes.NewBufferString(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := response{status: res.StatusCode, header: res.Header, raw: string(raw)}
	_ = json.Unmarshal(raw, &out.body)
	return out
}

func (c *apiClient) cookie(name string) string {
	u, _ := url.Parse(c.base + "/api/v1/auth/refresh")
	for _, ck := range c.http.Jar.Cookies(u) {
		if ck.Name == name {
			return ck.Value
		}
	}
	return ""
}

func (r response) want(t *testing.T, status int, what string) {
	t.Helper()
	if r.status != status {
		t.Fatalf("%s: status %d, want %d; body %s", what, r.status, status, r.raw)
	}
}

const registerBody = `{"email":"Misha@Example.com","password":"secret123","nickname":"misha"}`

// TC-AUTH-27: повний сценарій гравця — реєстрація, підтвердження email, вхід, сесія, вихід.
func TestAuthFlow_EndToEnd(t *testing.T) {
	api, _, mail := newAPI(t)

	// Без сесії захищені ендпоінти недоступні.
	api.send("GET", "/api/v1/me", "").want(t, http.StatusUnauthorized, "GET /me before login")

	// FR-AUTH-01: реєстрація.
	reg := api.send("POST", "/api/v1/auth/register", registerBody)
	reg.want(t, http.StatusCreated, "register")
	if reg.body["email"] != "misha@example.com" || reg.body["emailVerified"] != false {
		t.Errorf("register body = %v", reg.body)
	}

	// Перехід за посиланням із листа.
	link, err := url.Parse(mail.last(t))
	if err != nil || link.Path != "/api/v1/auth/verify" {
		t.Fatalf("verification link = %v", link)
	}
	verify := api.send("GET", link.Path+"?"+link.RawQuery, "")
	verify.want(t, http.StatusSeeOther, "verify email")
	if loc := verify.header.Get("Location"); loc != "http://app.test/?verified=1" {
		t.Errorf("verify redirect = %q", loc)
	}
	again := api.send("GET", link.Path+"?"+link.RawQuery, "")
	if loc := again.header.Get("Location"); loc != "http://app.test/?verified=0" {
		t.Errorf("second use of the link redirects to %q, want ?verified=0", loc)
	}

	// FR-AUTH-03: вхід ставить cookie, і з ними працює GET /me.
	api.send("POST", "/api/v1/auth/login", `{"email":"misha@example.com","password":"secret123"}`).want(t, http.StatusOK, "login")
	me := api.send("GET", "/api/v1/me", "")
	me.want(t, http.StatusOK, "GET /me after login")
	if me.body["nickname"] != "misha" || me.body["emailVerified"] != true {
		t.Errorf("me = %v, want verified misha", me.body)
	}

	// Оновлення сесії змінює refresh-токен.
	before := api.cookie("refresh_token")
	api.send("POST", "/api/v1/auth/refresh", "").want(t, http.StatusNoContent, "refresh")
	if after := api.cookie("refresh_token"); after == "" || after == before {
		t.Error("refresh must rotate the refresh_token cookie")
	}
	api.send("GET", "/api/v1/me", "").want(t, http.StatusOK, "GET /me after refresh")

	// Вихід: cookie очищено, сесії більше немає.
	api.send("POST", "/api/v1/auth/logout", "").want(t, http.StatusNoContent, "logout")
	api.send("GET", "/api/v1/me", "").want(t, http.StatusUnauthorized, "GET /me after logout")
	api.send("POST", "/api/v1/auth/refresh", "").want(t, http.StatusUnauthorized, "refresh after logout")
}

// TC-AUTH-28: сесія переживає закінчення access-токена завдяки refresh.
func TestAuthFlow_AccessExpiresRefreshRestores(t *testing.T) {
	api, clk, _ := newAPI(t)
	api.send("POST", "/api/v1/auth/register", registerBody).want(t, http.StatusCreated, "register")
	api.send("POST", "/api/v1/auth/login", `{"email":"misha@example.com","password":"secret123"}`).want(t, http.StatusOK, "login")

	clk.Advance(16 * time.Minute)
	expired := api.send("GET", "/api/v1/me", "")
	if expired.status != http.StatusUnauthorized {
		t.Fatalf("GET /me with an expired access token = %d, want 401", expired.status)
	}
	api.send("POST", "/api/v1/auth/refresh", "").want(t, http.StatusNoContent, "refresh after access expiry")
	api.send("GET", "/api/v1/me", "").want(t, http.StatusOK, "GET /me after refresh")
}

// TC-AUTH-29: запити, які API відхиляє ще до бізнес-логіки.
func TestAuthFlow_RejectedRequests(t *testing.T) {
	api, _, _ := newAPI(t)
	api.send("POST", "/api/v1/auth/register", registerBody).want(t, http.StatusCreated, "register")

	tests := []struct {
		name, path, body string
		headers          []string
		status           int
		code             string
	}{
		{"email format checked by OpenAPI", "/api/v1/auth/register", `{"email":"nope","password":"secret123","nickname":"olya"}`, nil, http.StatusBadRequest, "invalid"},
		{"missing nickname", "/api/v1/auth/register", `{"email":"o@b.co","password":"secret123"}`, nil, http.StatusBadRequest, "invalid"},
		{"duplicate email", "/api/v1/auth/register", `{"email":"misha@example.com","password":"secret123","nickname":"olya"}`, nil, http.StatusConflict, "conflict"},
		{"wrong password", "/api/v1/auth/login", `{"email":"misha@example.com","password":"wrong-pass"}`, nil, http.StatusUnauthorized, "unauthorized"},
		{"cross-site login (CSRF)", "/api/v1/auth/login", `{"email":"misha@example.com","password":"secret123"}`, []string{"Sec-Fetch-Site", "cross-site"}, http.StatusForbidden, "forbidden"},
		{"foreign Origin (CSRF)", "/api/v1/auth/login", `{"email":"misha@example.com","password":"secret123"}`, []string{"Origin", "https://evil.test"}, http.StatusForbidden, "forbidden"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := api.send("POST", tt.path, tt.body, tt.headers...)
			if r.status != tt.status || r.body["error"] != tt.code {
				t.Errorf("got %d %s, want %d %s", r.status, r.raw, tt.status, tt.code)
			}
			if r.header.Get("Set-Cookie") != "" {
				t.Error("rejected request must not set cookies")
			}
		})
	}
}

// TC-AUTH-30: після 5 невдалих входів шоста спроба блокується на 15 хв (NFR-SEC-04).
func TestAuthFlow_LoginLockout(t *testing.T) {
	api, clk, _ := newAPI(t)
	api.send("POST", "/api/v1/auth/register", registerBody).want(t, http.StatusCreated, "register")
	wrong := `{"email":"misha@example.com","password":"wrong-pass"}`
	right := `{"email":"misha@example.com","password":"secret123"}`

	for i := range 5 {
		api.send("POST", "/api/v1/auth/login", wrong).want(t, http.StatusUnauthorized, "failed login "+string(rune('1'+i)))
	}
	locked := api.send("POST", "/api/v1/auth/login", right)
	if locked.status != http.StatusTooManyRequests || locked.body["error"] != "rate_limited" || locked.header.Get("Retry-After") != "900" {
		t.Fatalf("6th login = %d %s, Retry-After %q; want 429 rate_limited, 900", locked.status, locked.raw, locked.header.Get("Retry-After"))
	}
	clk.Advance(15 * time.Minute)
	api.send("POST", "/api/v1/auth/login", right).want(t, http.StatusOK, "login after lockout")
}

// TC-AUTH-31: відповіді API не розкривають пароль, хеш чи токени в тілі.
func TestAuthFlow_NoSecretsInResponses(t *testing.T) {
	api, _, _ := newAPI(t)
	reg := api.send("POST", "/api/v1/auth/register", registerBody)
	login := api.send("POST", "/api/v1/auth/login", `{"email":"misha@example.com","password":"secret123"}`)
	for _, r := range []response{reg, login, api.send("GET", "/api/v1/me", "")} {
		lower := strings.ToLower(r.raw)
		if strings.Contains(lower, "secret123") || strings.Contains(lower, "password") || strings.Contains(r.raw, "$2a$") {
			t.Errorf("response leaks credentials: %s", r.raw)
		}
		if tok := api.cookie("refresh_token"); tok != "" && strings.Contains(r.raw, tok) {
			t.Errorf("response body contains the refresh token: %s", r.raw)
		}
	}
}
