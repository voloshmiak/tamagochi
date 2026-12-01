package auth

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/text"
)

type User struct {
	ID            string
	Email         string
	Nickname      string
	PasswordHash  []byte
	EmailVerified bool
	CreatedAt     time.Time
	// Avatar — id готового аватара з Avatars (FR-AUTH-05)
	Avatar string
}

type RegisterInput struct {
	Email    string
	Password string
	Nickname string
}

func (in RegisterInput) normalize() (RegisterInput, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil {
		return in, fmt.Errorf("%w: invalid email", apperr.ErrInvalid)
	}
	in.Email = strings.ToLower(addr.Address)
	if err := validatePassword(in.Password); err != nil {
		return in, err
	}
	nickname, err := cleanNickname(in.Nickname)
	if err != nil {
		return in, err
	}
	in.Nickname = nickname
	return in, nil
}

// cleanNickname прибирає зайві пробіли й перевіряє нікнейм (реєстрація і зміна нікнейма).
func cleanNickname(s string) (string, error) {
	nickname, ok := text.Clean(s)
	if !ok {
		return "", fmt.Errorf("%w: nickname contains forbidden characters", apperr.ErrInvalid)
	}
	if n := utf8.RuneCountInString(nickname); n < 3 || n > 20 {
		return "", fmt.Errorf("%w: nickname must be 3-20 characters", apperr.ErrInvalid)
	}
	return nickname, nil
}

var (
	ErrUserNotFound       = fmt.Errorf("%w: user", apperr.ErrNotFound)
	ErrEmailTaken         = fmt.Errorf("%w: email already registered", apperr.ErrConflict)
	ErrNicknameTaken      = fmt.Errorf("%w: nickname already taken", apperr.ErrConflict)
	ErrInvalidCredentials = fmt.Errorf("%w: invalid email or password", apperr.ErrUnauthorized)

	ErrVerificationInvalid = fmt.Errorf("%w: verification link is invalid or expired", apperr.ErrInvalid)
	ErrIdentityNotFound    = fmt.Errorf("%w: identity", apperr.ErrNotFound)
)

type UserRepository interface {
	Create(ctx context.Context, u User) error
	ByID(ctx context.Context, id string) (User, error)
	ByIDs(ctx context.Context, ids []string) ([]User, error)
	ByEmail(ctx context.Context, email string) (User, error)
	ByNickname(ctx context.Context, nickname string) (User, error)
	// SearchByNickname шукає гравців, чий нікнейм починається з prefix (без урахування регістру)
	SearchByNickname(ctx context.Context, prefix string, limit int) ([]User, error)
	MarkEmailVerified(ctx context.Context, id string) error
	// UpdateProfile змінює нікнейм і аватар; ErrNicknameTaken, якщо нікнейм зайнятий іншим гравцем
	UpdateProfile(ctx context.Context, id, nickname, avatar string) error
	// Delete видаляє гравця; дані в інших таблицях видаляє ON DELETE CASCADE
	Delete(ctx context.Context, id string) error
	// SetPassword міняє пароль і позначає email підтвердженим: посилання з листа доводить, що пошта гравця
	SetPassword(ctx context.Context, id string, hash []byte) error
}

type IdentityRepository interface {
	UserID(ctx context.Context, provider, subject string) (string, error)
	Link(ctx context.Context, provider, subject, userID string, at time.Time) error
}

type Verification struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
}

type VerificationRepository interface {
	Save(ctx context.Context, v Verification) error
	Consume(ctx context.Context, tokenHash string) (Verification, error)
}

type PasswordHasher interface {
	Hash(password string) ([]byte, error)
	Compare(hash []byte, password string) error
}

type Tokens struct {
	Access         string
	AccessExpires  time.Time
	Refresh        string
	RefreshID      string
	RefreshExpires time.Time
}

type TokenIssuer interface {
	Issue(userID string) (Tokens, error)
	VerifyAccess(token string) (userID string, err error)
	VerifyRefresh(token string) (userID string, tokenID string, err error)
}

type Mailer interface {
	SendVerification(ctx context.Context, email, link string) error
	SendPasswordReset(ctx context.Context, email, link string) error
}
