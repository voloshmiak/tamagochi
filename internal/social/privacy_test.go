package social

import (
	"context"
	"errors"
	"testing"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
)

// makeFriends робить u1 і u2 друзями
func makeFriends(t *testing.T, svc *Service) {
	t.Helper()
	ctx := context.Background()
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Accept(ctx, "u2", "u1"); err != nil {
		t.Fatal(err)
	}
}

func TestFriendSeesPet(t *testing.T) {
	svc, _ := newTestService()
	makeFriends(t, svc)

	pet, err := svc.PlayerPet(context.Background(), "u1", "u2")
	if err != nil {
		t.Fatalf("friend should see the pet: %v", err)
	}
	if pet.Name != "Bublyk" {
		t.Fatalf("pet = %+v", pet)
	}
}

func TestOwnerSeesOwnPet(t *testing.T) {
	svc, _ := newTestService()
	if _, err := svc.PlayerPet(context.Background(), "u2", "u2"); err != nil {
		t.Fatalf("owner should see own pet: %v", err)
	}
}

func TestNonFriendGetsForbidden(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	// просто чужий гравець
	if _, err := svc.PlayerPet(ctx, "u3", "u2"); !errors.Is(err, ErrNotFriends) || !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("stranger err = %v, want 403", err)
	}
	// запит надіслано, але ще не прийнято — теж не друзі
	if _, _, err := svc.SendRequest(ctx, "u3", "olesya"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PlayerPet(ctx, "u3", "u2"); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("pending err = %v, want 403", err)
	}
	// неіснуючий гравець: та сама відповідь, щоб не розкривати, хто є в грі
	if _, err := svc.PlayerPet(ctx, "u3", "nobody"); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("unknown player err = %v, want 403", err)
	}
}

func TestBlockEndsFriendshipAndHidesPet(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	makeFriends(t, svc)

	if err := svc.Block(ctx, "u2", "u1"); err != nil {
		t.Fatalf("block: %v", err)
	}
	if _, err := svc.PlayerPet(ctx, "u1", "u2"); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("blocked player err = %v, want 403", err)
	}
	friends, _ := svc.FriendList(ctx, "u1")
	if len(friends) != 0 {
		t.Fatalf("friendship should be gone: %+v", friends)
	}
	blocked, _ := svc.Blocked(ctx, "u2")
	if len(blocked) != 1 || blocked[0].ID != "u1" {
		t.Fatalf("blocked = %+v, want [u1]", blocked)
	}
}

func TestBlockedPlayerCannotSendRequest(t *testing.T) {
	svc, n := newTestService()
	ctx := context.Background()
	if err := svc.Block(ctx, "u2", "u1"); err != nil {
		t.Fatal(err)
	}
	// заблокований не дізнається про блокування: загальна відмова
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); !errors.Is(err, ErrCannotRequest) {
		t.Fatalf("err = %v, want ErrCannotRequest", err)
	}
	// той, хто заблокував, теж не може, доки не розблокує
	if _, _, err := svc.SendRequest(ctx, "u2", "misha"); !errors.Is(err, ErrCannotRequest) {
		t.Fatalf("err = %v, want ErrCannotRequest", err)
	}
	if len(n.sent) != 0 {
		t.Fatalf("no notifications expected, got %v", n.sent)
	}
}

func TestBlockRemovesPendingRequest(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Block(ctx, "u2", "u1"); err != nil {
		t.Fatal(err)
	}
	if requests, _ := svc.IncomingRequests(ctx, "u2"); len(requests) != 0 {
		t.Fatalf("request from blocked player still incoming: %+v", requests)
	}
}

func TestUnblock(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	makeFriends(t, svc)
	if err := svc.Block(ctx, "u2", "u1"); err != nil {
		t.Fatal(err)
	}

	// розблокувати може лише той, хто блокував
	if err := svc.Unblock(ctx, "u1", "u2"); !errors.Is(err, ErrNotBlocked) {
		t.Fatalf("err = %v, want ErrNotBlocked", err)
	}
	if err := svc.Unblock(ctx, "u2", "u1"); err != nil {
		t.Fatalf("unblock: %v", err)
	}
	// дружба не повертається, але новий запит можна надіслати
	if _, err := svc.PlayerPet(ctx, "u1", "u2"); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("err = %v, want 403 after unblock", err)
	}
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("request after unblock: %v", err)
	}
}

func TestBlockRules(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	if err := svc.Block(ctx, "u1", "u1"); !errors.Is(err, ErrSelfBlock) {
		t.Fatalf("self block err = %v", err)
	}
	if err := svc.Block(ctx, "u1", "nobody"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("unknown player err = %v", err)
	}
	// повторне блокування нічого не ламає
	for range 2 {
		if err := svc.Block(ctx, "u1", "u2"); err != nil {
			t.Fatal(err)
		}
	}
	// зустрічне блокування: пару вже заблоковано, контакту й так немає
	if err := svc.Block(ctx, "u2", "u1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PlayerPet(ctx, "u2", "u1"); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("err = %v, want 403", err)
	}
}

func TestFriendWithoutPet(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	makeFriends(t, svc)

	if _, err := svc.PlayerPet(ctx, "u2", "u1"); !errors.Is(err, ErrPetNotFound) {
		t.Fatalf("err = %v, want ErrPetNotFound", err)
	}
}
