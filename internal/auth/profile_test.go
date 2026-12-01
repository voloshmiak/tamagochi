package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
)

func ptr(s string) *string { return &s }

func meID(t *testing.T, svc *Service) string {
	t.Helper()
	u, err := svc.users.ByEmail(context.Background(), testEmail)
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestNewPlayerHasDefaultAvatar(t *testing.T) {
	svc, _ := newTestService(t)
	u, _ := svc.User(context.Background(), meID(t, svc))
	if u.Avatar != DefaultAvatar {
		t.Fatalf("avatar = %q, want %q", u.Avatar, DefaultAvatar)
	}
}

func TestChangeNicknameAndAvatar(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	id := meID(t, svc)

	u, err := svc.UpdateProfile(ctx, id, ProfileUpdate{Nickname: ptr("  Bublyk "), Avatar: ptr("fox")})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if u.Nickname != "Bublyk" || u.Avatar != "fox" {
		t.Fatalf("user = %+v", u)
	}
	saved, _ := svc.User(ctx, id)
	if saved.Nickname != "Bublyk" || saved.Avatar != "fox" {
		t.Fatalf("not saved: %+v", saved)
	}
	// лише аватар — нікнейм не змінюється
	u, err = svc.UpdateProfile(ctx, id, ProfileUpdate{Avatar: ptr("owl")})
	if err != nil || u.Nickname != "Bublyk" || u.Avatar != "owl" {
		t.Fatalf("avatar only: %+v %v", u, err)
	}
}

func TestNicknameRules(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	id := meID(t, svc)
	if _, err := svc.Register(ctx, RegisterInput{Email: "o@b.co", Password: testPassword, Nickname: "olesya"}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.UpdateProfile(ctx, id, ProfileUpdate{Nickname: ptr("OLESYA")}); !errors.Is(err, ErrNicknameTaken) {
		t.Fatalf("taken nickname err = %v", err)
	}
	if _, err := svc.UpdateProfile(ctx, id, ProfileUpdate{Nickname: ptr("ab")}); !errors.Is(err, apperr.ErrInvalid) {
		t.Fatalf("short nickname err = %v", err)
	}
	// свій нікнейм іншим регістром — можна
	if _, err := svc.UpdateProfile(ctx, id, ProfileUpdate{Nickname: ptr("MISHA")}); err != nil {
		t.Fatalf("own nickname in other case: %v", err)
	}
	if _, err := svc.UpdateProfile(ctx, id, ProfileUpdate{Avatar: ptr("dragon")}); !errors.Is(err, ErrBadAvatar) {
		t.Fatalf("unknown avatar err = %v", err)
	}
}

func TestDeleteAccount(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	id := meID(t, svc)
	tok := login(t, svc)

	if err := svc.DeleteAccount(ctx, id, "not-me", tok.Refresh); !errors.Is(err, ErrDeleteConfirm) {
		t.Fatalf("wrong confirmation err = %v", err)
	}
	if err := svc.DeleteAccount(ctx, id, " Misha ", tok.Refresh); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.User(ctx, id); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("user still exists: %v", err)
	}
	if _, _, err := svc.Login(ctx, testEmail, testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("login after delete err = %v", err)
	}
	if _, err := svc.Refresh(ctx, tok.Refresh); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("refresh after delete err = %v", err)
	}
	// email і нікнейм знову вільні
	if _, err := svc.Register(ctx, RegisterInput{Email: testEmail, Password: testPassword, Nickname: "misha"}); err != nil {
		t.Fatalf("register again: %v", err)
	}
}
