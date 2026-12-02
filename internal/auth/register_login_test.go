package auth

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/ratelimit"
)

// Тести FR-AUTH-01 (реєстрація з підтвердженням email) і FR-AUTH-03 (вхід, сесія).
// Тест-кейси, яким відповідають ці тести: docs/testing/auth-test-cases.md.

const verifyURL = "https://example.test/api/v1/auth/verify"

// verifyMailer запам'ятовує посилання з листів підтвердження; failWith імітує збій SMTP.
type verifyMailer struct {
	LogMailer
	links    []string
	failWith error
}

func (m *verifyMailer) SendVerification(_ context.Context, _, link string) error {
	m.links = append(m.links, link)
	return m.failWith
}

func (m *verifyMailer) lastToken(t *testing.T) string {
	t.Helper()
	if len(m.links) == 0 {
		t.Fatal("no verification email sent")
	}
	u, err := url.Parse(m.links[len(m.links)-1])
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("token")
}

type authFixture struct {
	svc    *Service
	clk    *clock.Manual
	users  *MemoryUserRepository
	mail   *verifyMailer
	tokens *JWTIssuer
	ctx    context.Context
}

func newAuthFixture(t *testing.T, lockout bool) *authFixture {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	f := &authFixture{
		clk:    clk,
		users:  NewMemoryUserRepository(),
		mail:   &verifyMailer{},
		tokens: &JWTIssuer{Secret: []byte("test-secret"), AccessTTL: 15 * time.Minute, RefreshTTL: 30 * 24 * time.Hour, Clock: clk},
		ctx:    context.Background(),
	}
	var guard LoginGuard
	if lockout {
		guard = CounterGuard{Counter: ratelimit.NewMemory(clk)}
	}
	f.svc = NewService(Deps{
		Users:         f.users,
		Verifications: NewMemoryVerificationRepository(),
		Guard:         guard,
		Hasher:        BcryptHasher{Cost: 4},
		Tokens:        f.tokens,
		Mailer:        f.mail,
		Refresh:       NewMemoryRefreshStore(clk),
		Clock:         clk,
		VerifyURL:     verifyURL,
	})
	return f
}

func (f *authFixture) register(t *testing.T) User {
	t.Helper()
	u, err := f.svc.Register(f.ctx, RegisterInput{Email: testEmail, Password: testPassword, Nickname: "misha"})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	return u
}

// TC-AUTH-01
func TestRegister_CreatesUnverifiedUser(t *testing.T) {
	f := newAuthFixture(t, false)
	u, err := f.svc.Register(f.ctx, RegisterInput{Email: "  Misha@Example.COM ", Password: testPassword, Nickname: "  misha  "})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if u.ID == "" || u.Email != "misha@example.com" || u.Nickname != "misha" {
		t.Errorf("user = %+v, want normalized email and trimmed nickname", u)
	}
	if u.EmailVerified {
		t.Error("new user must not be verified before following the email link")
	}
	if u.Avatar != DefaultAvatar || u.CreatedAt.IsZero() {
		t.Errorf("avatar = %q, createdAt = %v", u.Avatar, u.CreatedAt)
	}
	// Пароль зберігається лише як bcrypt-хеш (NFR-SEC-02).
	if strings.Contains(string(u.PasswordHash), testPassword) || !strings.HasPrefix(string(u.PasswordHash), "$2") {
		t.Errorf("password must be stored as a bcrypt hash, got %q", u.PasswordHash)
	}
	stored, err := f.users.ByEmail(f.ctx, "misha@example.com")
	if err != nil || stored.ID != u.ID {
		t.Fatalf("user not stored: %v", err)
	}
}

// TC-AUTH-02
func TestRegister_SendsVerificationLink(t *testing.T) {
	f := newAuthFixture(t, false)
	f.register(t)
	if len(f.mail.links) != 1 {
		t.Fatalf("sent %d verification emails, want 1", len(f.mail.links))
	}
	link := f.mail.links[0]
	if !strings.HasPrefix(link, verifyURL+"?token=") || len(f.mail.lastToken(t)) < 32 {
		t.Errorf("link = %q, want %s?token=<random token>", link, verifyURL)
	}
}

// TC-AUTH-03
func TestRegister_Validation(t *testing.T) {
	tests := []struct {
		name, email, password, nickname string
	}{
		{"invalid email", "not-an-email", testPassword, "misha"},
		{"empty email", "", testPassword, "misha"},
		{"password shorter than 8", testEmail, "1234567", "misha"},
		{"password longer than 72 bytes", testEmail, strings.Repeat("a", 73), "misha"},
		{"nickname shorter than 3", testEmail, testPassword, "mi"},
		{"nickname longer than 20", testEmail, testPassword, strings.Repeat("m", 21)},
		{"nickname with control character", testEmail, testPassword, "mi\x00sha"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAuthFixture(t, false)
			_, err := f.svc.Register(f.ctx, RegisterInput{Email: tt.email, Password: tt.password, Nickname: tt.nickname})
			if !errors.Is(err, apperr.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
			if len(f.mail.links) != 0 {
				t.Error("no email must be sent for invalid input")
			}
		})
	}
}

// TC-AUTH-04
func TestRegister_PasswordBoundaries(t *testing.T) {
	for _, password := range []string{"12345678", strings.Repeat("a", 72), "пароль12"} {
		f := newAuthFixture(t, false)
		if _, err := f.svc.Register(f.ctx, RegisterInput{Email: testEmail, Password: password, Nickname: "misha"}); err != nil {
			t.Errorf("password %q (%d bytes): %v", password, len(password), err)
		}
	}
}

// TC-AUTH-05
func TestRegister_Duplicates(t *testing.T) {
	f := newAuthFixture(t, false)
	f.register(t)

	_, err := f.svc.Register(f.ctx, RegisterInput{Email: strings.ToUpper(testEmail), Password: testPassword, Nickname: "other"})
	if !errors.Is(err, ErrEmailTaken) || !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("same email in other case: err = %v, want ErrEmailTaken", err)
	}
	_, err = f.svc.Register(f.ctx, RegisterInput{Email: "other@b.co", Password: testPassword, Nickname: "MISHA"})
	if !errors.Is(err, ErrNicknameTaken) || !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("same nickname in other case: err = %v, want ErrNicknameTaken", err)
	}
	if len(f.mail.links) != 1 {
		t.Errorf("rejected registrations must not send emails, sent %d", len(f.mail.links))
	}
}

// TC-AUTH-06
func TestRegister_MailFailureDoesNotBlockRegistration(t *testing.T) {
	f := newAuthFixture(t, false)
	f.mail.failWith = errors.New("smtp down")
	u := f.register(t)
	if _, err := f.users.ByID(f.ctx, u.ID); err != nil {
		t.Fatalf("user must be created even if the email could not be sent: %v", err)
	}
}

// TC-AUTH-07
func TestVerifyEmail(t *testing.T) {
	f := newAuthFixture(t, false)
	u := f.register(t)
	token := f.mail.lastToken(t)

	if err := f.svc.VerifyEmail(f.ctx, token); err != nil {
		t.Fatalf("VerifyEmail: %v", err)
	}
	got, _ := f.svc.User(f.ctx, u.ID)
	if !got.EmailVerified {
		t.Fatal("email must be verified after following the link")
	}
	// Посилання одноразове.
	if err := f.svc.VerifyEmail(f.ctx, token); !errors.Is(err, ErrVerificationInvalid) {
		t.Errorf("second use: err = %v, want ErrVerificationInvalid", err)
	}
}

// TC-AUTH-08
func TestVerifyEmail_InvalidOrExpired(t *testing.T) {
	f := newAuthFixture(t, false)
	u := f.register(t)
	token := f.mail.lastToken(t)

	if err := f.svc.VerifyEmail(f.ctx, "garbage"); !errors.Is(err, ErrVerificationInvalid) || !errors.Is(err, apperr.ErrInvalid) {
		t.Errorf("unknown token: err = %v, want ErrVerificationInvalid", err)
	}
	f.clk.Advance(VerificationTTL)
	if err := f.svc.VerifyEmail(f.ctx, token); !errors.Is(err, ErrVerificationInvalid) {
		t.Errorf("token after 48h: err = %v, want ErrVerificationInvalid", err)
	}
	if got, _ := f.svc.User(f.ctx, u.ID); got.EmailVerified {
		t.Error("expired link must not verify the email")
	}
}

// TC-AUTH-09
func TestVerifyEmail_ValidJustBeforeExpiry(t *testing.T) {
	f := newAuthFixture(t, false)
	f.register(t)
	f.clk.Advance(VerificationTTL - time.Second)
	if err := f.svc.VerifyEmail(f.ctx, f.mail.lastToken(t)); err != nil {
		t.Fatalf("token 1s before expiry: %v", err)
	}
}

// TC-AUTH-10
func TestLogin_IssuesSession(t *testing.T) {
	f := newAuthFixture(t, false)
	reg := f.register(t)

	u, tok, err := f.svc.Login(f.ctx, "  A@B.CO ", testPassword)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if u.ID != reg.ID {
		t.Errorf("logged in as %s, want %s", u.ID, reg.ID)
	}
	if userID, err := f.tokens.VerifyAccess(tok.Access); err != nil || userID != reg.ID {
		t.Errorf("access token: user %q, err %v", userID, err)
	}
	if userID, _, err := f.tokens.VerifyRefresh(tok.Refresh); err != nil || userID != reg.ID {
		t.Errorf("refresh token: user %q, err %v", userID, err)
	}
	// Терміни дії: access — 15 хв, refresh — 30 днів (NFR-SEC-03).
	now := f.clk.Now()
	if tok.AccessExpires.Sub(now) != 15*time.Minute || tok.RefreshExpires.Sub(now) != 30*24*time.Hour {
		t.Errorf("expires in %v / %v, want 15m / 720h", tok.AccessExpires.Sub(now), tok.RefreshExpires.Sub(now))
	}
	if _, err := f.svc.Refresh(f.ctx, tok.Refresh); err != nil {
		t.Errorf("refresh token from login must be usable: %v", err)
	}
}

// TC-AUTH-11
func TestLogin_UnverifiedEmailCanLogIn(t *testing.T) {
	f := newAuthFixture(t, false)
	f.register(t)
	u, _, err := f.svc.Login(f.ctx, testEmail, testPassword)
	if err != nil || u.EmailVerified {
		t.Fatalf("Login before verification: user %+v, err %v; want success with emailVerified=false", u, err)
	}
}

// TC-AUTH-12
func TestLogin_WrongCredentialsLookTheSame(t *testing.T) {
	f := newAuthFixture(t, false)
	f.register(t)
	tests := []struct{ name, email, password string }{
		{"wrong password", testEmail, "wrong-password"},
		{"unknown email", "nobody@b.co", testPassword},
		{"empty password", testEmail, ""},
	}
	var messages []string
	for _, tt := range tests {
		_, tok, err := f.svc.Login(f.ctx, tt.email, tt.password)
		if !errors.Is(err, ErrInvalidCredentials) || !errors.Is(err, apperr.ErrUnauthorized) {
			t.Errorf("%s: err = %v, want ErrInvalidCredentials", tt.name, err)
		}
		if tok.Access != "" || tok.Refresh != "" {
			t.Errorf("%s: tokens issued on failed login", tt.name)
		}
		messages = append(messages, err.Error())
	}
	// Невідомий email і невірний пароль дають однакову відповідь: не можна дізнатися, хто зареєстрований.
	if messages[0] != messages[1] {
		t.Errorf("messages differ: %q vs %q", messages[0], messages[1])
	}
}

// TC-AUTH-13
func TestLogin_OAuthOnlyAccountHasNoPassword(t *testing.T) {
	f := newAuthFixture(t, false)
	_ = f.users.Create(f.ctx, User{ID: "g1", Email: "g@b.co", Nickname: "google", PasswordHash: []byte{}})
	if _, _, err := f.svc.Login(f.ctx, "g@b.co", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("account without password: err = %v, want ErrInvalidCredentials", err)
	}
}

// TC-AUTH-14
func TestLogin_LockoutAfterFiveFailures(t *testing.T) {
	f := newAuthFixture(t, true)
	f.register(t)

	for i := range MaxLoginFailures {
		if _, _, err := f.svc.Login(f.ctx, testEmail, "wrong-password"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("failure %d: err = %v", i+1, err)
		}
	}
	// Шоста спроба блокується навіть із правильним паролем (NFR-SEC-04).
	_, _, err := f.svc.Login(f.ctx, testEmail, testPassword)
	var limit *ratelimit.LimitError
	if !errors.As(err, &limit) || !errors.Is(err, apperr.ErrRateLimited) {
		t.Fatalf("6th attempt: err = %v, want rate limit", err)
	}
	if limit.RetryAfter() != LoginLockout {
		t.Errorf("RetryAfter = %v, want %v", limit.RetryAfter(), LoginLockout)
	}
	// Блокування стосується лише цього email.
	if _, err := f.svc.Register(f.ctx, RegisterInput{Email: "other@b.co", Password: testPassword, Nickname: "other"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Login(f.ctx, "other@b.co", testPassword); err != nil {
		t.Errorf("other account must not be locked: %v", err)
	}

	f.clk.Advance(LoginLockout)
	if _, _, err := f.svc.Login(f.ctx, testEmail, testPassword); err != nil {
		t.Errorf("login after lockout window: %v", err)
	}
}

// TC-AUTH-15
func TestLogin_SuccessResetsFailureCounter(t *testing.T) {
	f := newAuthFixture(t, true)
	f.register(t)

	for range MaxLoginFailures - 1 {
		_, _, _ = f.svc.Login(f.ctx, testEmail, "wrong-password")
	}
	if _, _, err := f.svc.Login(f.ctx, testEmail, testPassword); err != nil {
		t.Fatalf("login with 4 failures: %v", err)
	}
	for range MaxLoginFailures - 1 {
		_, _, _ = f.svc.Login(f.ctx, testEmail, "wrong-password")
	}
	if _, _, err := f.svc.Login(f.ctx, testEmail, testPassword); err != nil {
		t.Fatalf("counter must restart after a successful login: %v", err)
	}
}

// TC-AUTH-16
func TestAccessToken_ExpiresAfter15Minutes(t *testing.T) {
	f := newAuthFixture(t, false)
	f.register(t)
	_, tok, _ := f.svc.Login(f.ctx, testEmail, testPassword)

	f.clk.Advance(15*time.Minute - time.Second)
	if _, err := f.tokens.VerifyAccess(tok.Access); err != nil {
		t.Fatalf("access token before expiry: %v", err)
	}
	f.clk.Advance(2 * time.Second)
	if _, err := f.tokens.VerifyAccess(tok.Access); err == nil {
		t.Fatal("access token must expire after 15 minutes")
	}
	// Refresh-токен цієї ж сесії ще дійсний — клієнт оновлює сесію без повторного входу.
	if _, err := f.svc.Refresh(f.ctx, tok.Refresh); err != nil {
		t.Errorf("refresh after access expiry: %v", err)
	}
}

// TC-AUTH-17
func TestTokens_ForgedOrWrongType(t *testing.T) {
	f := newAuthFixture(t, false)
	f.register(t)
	_, tok, _ := f.svc.Login(f.ctx, testEmail, testPassword)

	other := &JWTIssuer{Secret: []byte("attacker"), AccessTTL: time.Hour, RefreshTTL: time.Hour, Clock: f.clk}
	forged, _ := other.Issue("someone")
	if _, err := f.tokens.VerifyAccess(forged.Access); err == nil {
		t.Error("token signed with another secret must be rejected")
	}
	if _, err := f.tokens.VerifyAccess(tok.Refresh); err == nil {
		t.Error("refresh token must not work as an access token")
	}
	if _, err := f.svc.Refresh(f.ctx, forged.Refresh); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("forged refresh: err = %v, want ErrInvalidCredentials", err)
	}
}

// TC-AUTH-18
func TestRefresh_DeletedUser(t *testing.T) {
	f := newAuthFixture(t, false)
	u := f.register(t)
	_, tok, _ := f.svc.Login(f.ctx, testEmail, testPassword)
	if err := f.users.Delete(f.ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Refresh(f.ctx, tok.Refresh); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("refresh of deleted user: err = %v, want ErrInvalidCredentials", err)
	}
}
