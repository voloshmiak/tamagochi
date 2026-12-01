package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/id"
)

const (
	// PasswordResetTTL — скільки діє посилання з листа (FR-AUTH-04)
	PasswordResetTTL = time.Hour
	// PasswordResetCooldown — не частіше одного листа на хвилину для одного гравця, щоб не засипати скриньку
	PasswordResetCooldown = time.Minute
)

var ErrResetInvalid = fmt.Errorf("%w: reset link is invalid or expired", apperr.ErrInvalid)

// ResetToken — посилання на скидання пароля. У базі лише хеш токена: витік таблиці не дає зайти в акаунт.
type ResetToken struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
}

type PasswordResetRepository interface {
	Save(ctx context.Context, t ResetToken) error
	// Consume видаляє і повертає токен (одноразовий); ErrResetInvalid, якщо такого немає
	Consume(ctx context.Context, tokenHash string) (ResetToken, error)
	// ExistsExpiringAfter — чи є в гравця посилання, що спливає пізніше за t (тобто видане нещодавно)
	ExistsExpiringAfter(ctx context.Context, userID string, t time.Time) (bool, error)
	// DeleteForUser видаляє всі посилання гравця: після зміни пароля старі листи вже не працюють
	DeleteForUser(ctx context.Context, userID string) error
}

func validatePassword(p string) error {
	if utf8.RuneCountInString(p) < 8 {
		return fmt.Errorf("%w: password must be at least 8 characters", apperr.ErrInvalid)
	}
	if len(p) > 72 {
		return fmt.Errorf("%w: password must be at most 72 bytes", apperr.ErrInvalid)
	}
	return nil
}

// RequestPasswordReset надсилає лист із посиланням на скидання пароля (FR-AUTH-04).
// Відповідь однакова для відомого й невідомого email, щоб не можна було перевірити, хто зареєстрований.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.users.ByEmail(ctx, email)
	if errors.Is(err, ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	now := s.clock.Now()
	recent, err := s.resets.ExistsExpiringAfter(ctx, u.ID, now.Add(PasswordResetTTL-PasswordResetCooldown))
	if err != nil {
		return err
	}
	if recent {
		slog.InfoContext(ctx, "password reset already requested recently", "user", u.ID)
		return nil
	}

	token := id.New()
	t := ResetToken{TokenHash: hashToken(token), UserID: u.ID, ExpiresAt: now.Add(PasswordResetTTL)}
	if err := s.resets.Save(ctx, t); err != nil {
		return err
	}
	if err := s.mailer.SendPasswordReset(ctx, u.Email, s.resetURL+token); err != nil {
		slog.ErrorContext(ctx, "send password reset email", "user", u.ID, "err", err)
	}
	return nil
}

// ResetPassword ставить новий пароль за токеном з листа. Токен одноразовий і діє PasswordResetTTL.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	// пароль перевіряємо до Consume: через закороткий пароль посилання не має згоріти
	if err := validatePassword(password); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return err
	}
	t, err := s.resets.Consume(ctx, hashToken(token))
	if err != nil {
		return err
	}
	if !t.ExpiresAt.After(s.clock.Now()) {
		return ErrResetInvalid
	}
	u, err := s.users.ByID(ctx, t.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return ErrResetInvalid
	}
	if err != nil {
		return err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.users.SetPassword(ctx, u.ID, hash); err != nil {
			return err
		}
		return s.resets.DeleteForUser(ctx, u.ID)
	})
	if err != nil {
		return err
	}
	// хто скинув пароль, той знову може входити, навіть якщо до цього вичерпав спроби
	if err := s.guard.Succeeded(ctx, u.Email); err != nil {
		slog.WarnContext(ctx, "reset failed logins", "err", err)
	}
	slog.InfoContext(ctx, "password reset", "user", u.ID)
	return nil
}

type MemoryPasswordResetRepository struct {
	mu     sync.Mutex
	byHash map[string]ResetToken
}

func NewMemoryPasswordResetRepository() *MemoryPasswordResetRepository {
	return &MemoryPasswordResetRepository{byHash: make(map[string]ResetToken)}
}

func (r *MemoryPasswordResetRepository) Save(_ context.Context, t ResetToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byHash[t.TokenHash] = t
	return nil
}

func (r *MemoryPasswordResetRepository) Consume(_ context.Context, tokenHash string) (ResetToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.byHash[tokenHash]
	if !ok {
		return ResetToken{}, ErrResetInvalid
	}
	delete(r.byHash, tokenHash)
	return t, nil
}

func (r *MemoryPasswordResetRepository) ExistsExpiringAfter(_ context.Context, userID string, after time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.byHash {
		if t.UserID == userID && t.ExpiresAt.After(after) {
			return true, nil
		}
	}
	return false, nil
}

func (r *MemoryPasswordResetRepository) DeleteForUser(_ context.Context, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, t := range r.byHash {
		if t.UserID == userID {
			delete(r.byHash, hash)
		}
	}
	return nil
}
