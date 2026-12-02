package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/api/oapi"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

// HTTP-рівень FR-AUTH-01 і FR-AUTH-03: статуси, тіла відповідей і cookie сесії.

func newTestHandler(t *testing.T, secure bool) (*Handler, *authFixture) {
	t.Helper()
	f := newAuthFixture(t, false)
	return NewHandler(f.svc, HandlerOptions{SecureCookie: secure, AppURL: "https://app.test", Clock: f.clk}), f
}

func do(h http.HandlerFunc, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func cookieByName(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var e oapi.Error
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatalf("decode error body %q: %v", w.Body.String(), err)
	}
	return e.Error
}

// TC-AUTH-19
func TestHandler_Register(t *testing.T) {
	h, _ := newTestHandler(t, false)

	w := do(h.Register, `{"email":"A@B.co","password":"secret123","nickname":"misha"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("register = %d %s, want 201", w.Code, w.Body)
	}
	var u oapi.User
	_ = json.Unmarshal(w.Body.Bytes(), &u)
	if u.Email != "a@b.co" || u.Nickname != "misha" || u.EmailVerified || u.Id == "" {
		t.Errorf("user = %+v", u)
	}
	if strings.Contains(w.Body.String(), "secret123") || strings.Contains(strings.ToLower(w.Body.String()), "password") {
		t.Error("response must not contain the password or its hash")
	}
	if len(w.Result().Cookies()) != 0 {
		t.Error("registration must not start a session")
	}

	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"duplicate email", `{"email":"a@b.co","password":"secret123","nickname":"other"}`, http.StatusConflict, "conflict"},
		{"short password", `{"email":"x@b.co","password":"short","nickname":"other"}`, http.StatusBadRequest, "invalid"},
		{"malformed JSON", `{"email":`, http.StatusBadRequest, "invalid"},
		{"unknown field", `{"email":"x@b.co","password":"secret123","nickname":"other","admin":true}`, http.StatusBadRequest, "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(h.Register, tt.body)
			if w.Code != tt.status || errorCode(t, w) != tt.code {
				t.Errorf("got %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
		})
	}
}

// TC-AUTH-20
func TestHandler_VerifyEmailRedirects(t *testing.T) {
	h, f := newTestHandler(t, false)
	f.register(t)
	token := f.mail.lastToken(t)

	verify := func(token string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.VerifyEmail(w, httptest.NewRequest(http.MethodGet, "/", nil), oapi.VerifyEmailParams{Token: token})
		return w
	}
	if w := verify(token); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "https://app.test/?verified=1" {
		t.Errorf("valid link = %d → %q, want 303 → ?verified=1", w.Code, w.Header().Get("Location"))
	}
	if w := verify(token); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "https://app.test/?verified=0" {
		t.Errorf("reused link = %d → %q, want 303 → ?verified=0", w.Code, w.Header().Get("Location"))
	}
}

// TC-AUTH-21
func TestHandler_LoginSetsSessionCookies(t *testing.T) {
	for _, secure := range []bool{false, true} {
		h, f := newTestHandler(t, secure)
		f.register(t)

		w := do(h.Login, `{"email":"a@b.co","password":"secret123"}`)
		if w.Code != http.StatusOK {
			t.Fatalf("login = %d %s, want 200", w.Code, w.Body)
		}
		access, refresh := cookieByName(w, httpx.AccessCookie), cookieByName(w, refreshCookie)
		if access == nil || refresh == nil {
			t.Fatalf("cookies = %v, want access_token and refresh_token", w.Result().Cookies())
		}
		for _, c := range []*http.Cookie{access, refresh} {
			if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Secure != secure || c.Value == "" {
				t.Errorf("cookie %s: HttpOnly=%v SameSite=%v Secure=%v, want true/Strict/%v", c.Name, c.HttpOnly, c.SameSite, c.Secure, secure)
			}
		}
		// Refresh-токен іде лише на /api/v1/auth, тож не потрапляє в решту запитів.
		if access.Path != "/" || refresh.Path != "/api/v1/auth" {
			t.Errorf("paths = %q / %q, want / and /api/v1/auth", access.Path, refresh.Path)
		}
		now := f.clk.Now()
		if access.Expires.Sub(now) != 15*time.Minute || refresh.Expires.Sub(now) != 30*24*time.Hour {
			t.Errorf("cookie expiry %v / %v", access.Expires.Sub(now), refresh.Expires.Sub(now))
		}
		// Токени в cookie, а не в тілі відповіді: JavaScript сторінки їх не бачить.
		if strings.Contains(w.Body.String(), access.Value) {
			t.Error("access token must not be in the response body")
		}
	}
}

// TC-AUTH-22
func TestHandler_LoginFailure(t *testing.T) {
	h, f := newTestHandler(t, false)
	f.register(t)

	w := do(h.Login, `{"email":"a@b.co","password":"wrong-password"}`)
	if w.Code != http.StatusUnauthorized || errorCode(t, w) != "unauthorized" {
		t.Errorf("wrong password = %d %s, want 401 unauthorized", w.Code, w.Body)
	}
	if len(w.Result().Cookies()) != 0 {
		t.Error("failed login must not set cookies")
	}
	if w := do(h.Login, `not json`); w.Code != http.StatusBadRequest {
		t.Errorf("malformed body = %d, want 400", w.Code)
	}
}

// TC-AUTH-23
func TestHandler_RefreshRotatesCookies(t *testing.T) {
	h, f := newTestHandler(t, false)
	f.register(t)
	login := do(h.Login, `{"email":"a@b.co","password":"secret123"}`)
	oldRefresh := cookieByName(login, refreshCookie)

	w := do(h.Refresh, "", oldRefresh)
	if w.Code != http.StatusNoContent {
		t.Fatalf("refresh = %d %s, want 204", w.Code, w.Body)
	}
	newRefresh := cookieByName(w, refreshCookie)
	if newRefresh == nil || newRefresh.Value == oldRefresh.Value || cookieByName(w, httpx.AccessCookie) == nil {
		t.Fatal("refresh must set a new access and refresh cookie")
	}

	// Повторне використання старого refresh: 401 і cookie очищено.
	w = do(h.Refresh, "", oldRefresh)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("reused refresh = %d, want 401", w.Code)
	}
	if c := cookieByName(w, refreshCookie); c == nil || c.Value != "" || !c.Expires.Before(f.clk.Now()) {
		t.Errorf("reused refresh must clear the cookie, got %+v", c)
	}
}

// TC-AUTH-24
func TestHandler_RefreshWithoutCookie(t *testing.T) {
	h, _ := newTestHandler(t, false)
	if w := do(h.Refresh, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("refresh without cookie = %d, want 401", w.Code)
	}
}

// TC-AUTH-25
func TestHandler_LogoutClearsCookies(t *testing.T) {
	h, f := newTestHandler(t, false)
	f.register(t)
	login := do(h.Login, `{"email":"a@b.co","password":"secret123"}`)
	refresh := cookieByName(login, refreshCookie)

	w := do(h.Logout, "", refresh)
	if w.Code != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", w.Code)
	}
	for _, name := range []string{httpx.AccessCookie, refreshCookie} {
		if c := cookieByName(w, name); c == nil || c.Value != "" || c.Expires.After(time.Unix(0, 0)) {
			t.Errorf("logout must expire cookie %s, got %+v", name, c)
		}
	}
	if w := do(h.Refresh, "", refresh); w.Code != http.StatusUnauthorized {
		t.Errorf("refresh after logout = %d, want 401", w.Code)
	}
	// Вихід без сесії теж успішний.
	if w := do(h.Logout, ""); w.Code != http.StatusNoContent {
		t.Errorf("logout without cookie = %d, want 204", w.Code)
	}
}

// TC-AUTH-26
func TestHandler_GetMe(t *testing.T) {
	h, f := newTestHandler(t, false)
	u := f.register(t)

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r = r.WithContext(httpx.WithUserID(r.Context(), u.ID))
	w := httptest.NewRecorder()
	h.GetMe(w, r)
	var got oapi.User
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != http.StatusOK || got.Id != u.ID || got.Email != u.Email {
		t.Errorf("GetMe = %d %+v", w.Code, got)
	}
}
