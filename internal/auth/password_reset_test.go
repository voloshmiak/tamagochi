package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
)

// captureMailer запам'ятовує посилання з листів про скидання пароля
type captureMailer struct {
	LogMailer
	resets []string
}

func (m *captureMailer) SendPasswordReset(_ context.Context, _, link string) error {
	m.resets = append(m.resets, link)
	return nil
}

func newResetService(t *testing.T) (*Service, *captureMailer, *clock.Manual) {
	t.Helper()
	clk := clock.NewManual(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	mail := &captureMailer{}
	svc := NewService(Deps{
		Users:         NewMemoryUserRepository(),
		Verifications: NewMemoryVerificationRepository(),
		Resets:        NewMemoryPasswordResetRepository(),
		Hasher:        BcryptHasher{Cost: 4},
		Tokens:        &JWTIssuer{Secret: []byte("test-secret"), AccessTTL: time.Minute, RefreshTTL: time.Hour, Clock: clk},
		Mailer:        mail,
		Refresh:       NewMemoryRefreshStore(clk),
		Clock:         clk,
		ResetURL:      "https://example.test/#reset=",
	})
	if _, err := svc.Register(context.Background(), RegisterInput{Email: testEmail, Password: testPassword, Nickname: "misha"}); err != nil {
		t.Fatal(err)
	}
	return svc, mail, clk
}

// requestToken просить скидання і повертає токен з останнього листа
func requestToken(t *testing.T, svc *Service, mail *captureMailer) string {
	t.Helper()
	if err := svc.RequestPasswordReset(context.Background(), " A@B.co "); err != nil {
		t.Fatal(err)
	}
	if len(mail.resets) == 0 {
		t.Fatal("no reset email sent")
	}
	link := mail.resets[len(mail.resets)-1]
	token, ok := strings.CutPrefix(link, "https://example.test/#reset=")
	if !ok || token == "" {
		t.Fatalf("unexpected link %q", link)
	}
	return token
}

func TestResetPassword(t *testing.T) {
	svc, mail, _ := newResetService(t)
	ctx := context.Background()
	token := requestToken(t, svc, mail)

	if err := svc.ResetPassword(ctx, token, "new-password"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, _, err := svc.Login(ctx, testEmail, "new-password"); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
	if _, _, err := svc.Login(ctx, testEmail, testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still works: %v", err)
	}
	u, _ := svc.users.ByEmail(ctx, testEmail)
	if !u.EmailVerified {
		t.Fatal("email should be verified after reset by link")
	}
}

func TestResetLinkWorksOnce(t *testing.T) {
	svc, mail, _ := newResetService(t)
	ctx := context.Background()
	token := requestToken(t, svc, mail)

	if err := svc.ResetPassword(ctx, token, "new-password"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResetPassword(ctx, token, "another-pass"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("second use err = %v, want ErrResetInvalid", err)
	}
}

func TestResetLinkExpiresAfterHour(t *testing.T) {
	svc, mail, clk := newResetService(t)
	token := requestToken(t, svc, mail)

	clk.Advance(PasswordResetTTL + time.Second)
	err := svc.ResetPassword(context.Background(), token, "new-password")
	if !errors.Is(err, ErrResetInvalid) || !errors.Is(err, apperr.ErrInvalid) {
		t.Fatalf("err = %v, want ErrResetInvalid", err)
	}
}

func TestResetLinkValidJustBeforeHour(t *testing.T) {
	svc, mail, clk := newResetService(t)
	token := requestToken(t, svc, mail)

	clk.Advance(PasswordResetTTL - time.Second)
	if err := svc.ResetPassword(context.Background(), token, "new-password"); err != nil {
		t.Fatalf("link should still work: %v", err)
	}
}

func TestShortPasswordDoesNotBurnLink(t *testing.T) {
	svc, mail, _ := newResetService(t)
	ctx := context.Background()
	token := requestToken(t, svc, mail)

	if err := svc.ResetPassword(ctx, token, "short"); !errors.Is(err, apperr.ErrInvalid) {
		t.Fatalf("err = %v, want invalid", err)
	}
	if err := svc.ResetPassword(ctx, token, "long-enough"); err != nil {
		t.Fatalf("link should still work after a rejected password: %v", err)
	}
}

func TestNewPasswordInvalidatesOtherLinks(t *testing.T) {
	svc, mail, clk := newResetService(t)
	ctx := context.Background()
	first := requestToken(t, svc, mail)
	clk.Advance(PasswordResetCooldown)
	second := requestToken(t, svc, mail)

	if err := svc.ResetPassword(ctx, second, "new-password"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResetPassword(ctx, first, "other-password"); !errors.Is(err, ErrResetInvalid) {
		t.Fatalf("older link err = %v, want ErrResetInvalid", err)
	}
}

func TestUnknownEmailLooksTheSame(t *testing.T) {
	svc, mail, _ := newResetService(t)

	if err := svc.RequestPasswordReset(context.Background(), "nobody@b.co"); err != nil {
		t.Fatalf("err = %v, want nil (no account enumeration)", err)
	}
	if len(mail.resets) != 0 {
		t.Fatalf("email sent to unknown address: %v", mail.resets)
	}
}

func TestResetEmailCooldown(t *testing.T) {
	svc, mail, clk := newResetService(t)
	requestToken(t, svc, mail)
	requestToken(t, svc, mail) // одразу вдруге: лист не надсилається
	if len(mail.resets) != 1 {
		t.Fatalf("emails = %d, want 1 within cooldown", len(mail.resets))
	}
	clk.Advance(PasswordResetCooldown)
	requestToken(t, svc, mail)
	if len(mail.resets) != 2 {
		t.Fatalf("emails = %d, want 2 after cooldown", len(mail.resets))
	}
}
