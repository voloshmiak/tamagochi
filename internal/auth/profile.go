package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
)

// DefaultAvatar отримує кожен новий гравець.
const DefaultAvatar = "cat"

// Avatars — готові аватари (FR-AUTH-05). Завантаження власних картинок немає:
// не треба зберігати файли й перевіряти, що в них.
var Avatars = []string{"cat", "fox", "bunny", "bear", "panda", "frog", "owl", "chick"}

var (
	ErrBadAvatar     = fmt.Errorf("%w: unknown avatar", apperr.ErrInvalid)
	ErrDeleteConfirm = fmt.Errorf("%w: confirmation does not match your nickname", apperr.ErrInvalid)
)

// ProfileUpdate — що змінити; nil означає «залишити як є».
type ProfileUpdate struct {
	Nickname *string
	Avatar   *string
}

// UpdateProfile змінює нікнейм і/або аватар гравця (FR-AUTH-05).
// Нікнейм перевіряється так само, як під час реєстрації, і має бути вільним
// (власний нікнейм можна переписати іншим регістром).
func (s *Service) UpdateProfile(ctx context.Context, userID string, in ProfileUpdate) (User, error) {
	u, err := s.users.ByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if in.Nickname != nil {
		nickname, err := cleanNickname(*in.Nickname)
		if err != nil {
			return User{}, err
		}
		other, err := s.users.ByNickname(ctx, nickname)
		switch {
		case err == nil && other.ID != u.ID:
			return User{}, ErrNicknameTaken
		case err != nil && !errors.Is(err, ErrUserNotFound):
			return User{}, err
		}
		u.Nickname = nickname
	}
	if in.Avatar != nil {
		if !slices.Contains(Avatars, *in.Avatar) {
			return User{}, ErrBadAvatar
		}
		u.Avatar = *in.Avatar
	}
	if err := s.users.UpdateProfile(ctx, u.ID, u.Nickname, u.Avatar); err != nil {
		return User{}, err
	}
	return u, nil
}

// DeleteAccount видаляє обліковий запис разом з усіма даними (FR-AUTH-05):
// улюбленця, інвентар, друзів, підписки й налаштування видаляє ON DELETE CASCADE.
// Для підтвердження гравець вводить свій нікнейм — так працює й для входу через Google/GitHub без пароля.
// refresh — поточна сесія; її відкликаємо, решта сесій перестане оновлюватись, бо гравця вже немає.
func (s *Service) DeleteAccount(ctx context.Context, userID, confirmNickname, refresh string) error {
	u, err := s.users.ByID(ctx, userID)
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(confirmNickname), u.Nickname) {
		return ErrDeleteConfirm
	}
	if err := s.users.Delete(ctx, u.ID); err != nil {
		return err
	}
	if refresh != "" {
		if err := s.Logout(ctx, refresh); err != nil {
			slog.WarnContext(ctx, "revoke session of deleted account", "user", u.ID, "err", err)
		}
	}
	slog.InfoContext(ctx, "account deleted", "user", u.ID)
	return nil
}

func (r *MemoryUserRepository) UpdateProfile(_ context.Context, id, nickname, avatar string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return ErrUserNotFound
	}
	for _, other := range r.users {
		if other.ID != id && strings.EqualFold(other.Nickname, nickname) {
			return ErrNicknameTaken
		}
	}
	u.Nickname = nickname
	u.Avatar = avatar
	r.users[id] = u
	return nil
}

func (r *MemoryUserRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[id]; !ok {
		return ErrUserNotFound
	}
	delete(r.users, id)
	return nil
}
