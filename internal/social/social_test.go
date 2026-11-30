package social

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
)

// fakeUsers — простий каталог гравців для тестів
type fakeUsers struct {
	players []Player
}

func (f fakeUsers) ByID(_ context.Context, id string) (Player, error) {
	for _, p := range f.players {
		if p.ID == id {
			return p, nil
		}
	}
	return Player{}, ErrPlayerNotFound
}

func (f fakeUsers) ByNickname(_ context.Context, nickname string) (Player, error) {
	for _, p := range f.players {
		if strings.EqualFold(p.Nickname, nickname) {
			return p, nil
		}
	}
	return Player{}, ErrPlayerNotFound
}

func (f fakeUsers) SearchByNickname(_ context.Context, prefix string, limit int) ([]Player, error) {
	var out []Player
	for _, p := range f.players {
		if strings.HasPrefix(strings.ToLower(p.Nickname), strings.ToLower(prefix)) {
			out = append(out, p)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

type fakePets map[string]PetSummary

func (f fakePets) PetSummary(_ context.Context, ownerID string) (PetSummary, bool, error) {
	p, ok := f[ownerID]
	return p, ok, nil
}

type fakeNotifier struct {
	sent []string
}

func (n *fakeNotifier) FriendRequest(_ context.Context, from, to string) {
	n.sent = append(n.sent, from+"->"+to)
}

func newTestService() (*Service, *fakeNotifier) {
	svc, _, n := newTestServiceWithRepo()
	return svc, n
}

func newTestServiceWithRepo() (*Service, *MemoryRepository, *fakeNotifier) {
	users := fakeUsers{players: []Player{
		{ID: "u1", Nickname: "misha"},
		{ID: "u2", Nickname: "olesya"},
		{ID: "u3", Nickname: "oleg"},
		{ID: "u4", Nickname: "petro"},
	}}
	pets := fakePets{
		"u2": {Name: "Bublyk", Appearance: "cat", Stage: "baby", Satiety: 70, Mood: 15, Energy: 50, Cleanliness: 90},
	}
	repo := NewMemoryRepository()
	n := &fakeNotifier{}
	c := clock.NewManual(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	return NewService(repo, users, pets, n, c), repo, n
}

func TestSendRequest(t *testing.T) {
	svc, n := newTestService()
	ctx := context.Background()

	rel, to, err := svc.SendRequest(ctx, "u1", "Olesya")
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	if to.ID != "u2" || rel.Status != StatusPending || rel.From != "u1" {
		t.Fatalf("unexpected result: %+v %+v", rel, to)
	}
	if len(n.sent) != 1 || n.sent[0] != "u1->u2" {
		t.Fatalf("notifications = %v, want [u1->u2]", n.sent)
	}
}

func TestSendRequestToYourselfIsRejected(t *testing.T) {
	svc, n := newTestService()

	_, _, err := svc.SendRequest(context.Background(), "u1", "misha")
	if !errors.Is(err, ErrSelfRequest) || !errors.Is(err, apperr.ErrInvalid) {
		t.Fatalf("err = %v, want ErrSelfRequest", err)
	}
	if len(n.sent) != 0 {
		t.Fatalf("no notification expected, got %v", n.sent)
	}
}

func TestRepeatedRequestIsRejected(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("first request: %v", err)
	}
	_, _, err := svc.SendRequest(ctx, "u1", "olesya")
	if !errors.Is(err, ErrRequestExists) || !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("err = %v, want ErrRequestExists", err)
	}
}

func TestRequestBackIsRejected(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()

	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("first request: %v", err)
	}
	_, _, err := svc.SendRequest(ctx, "u2", "misha")
	if !errors.Is(err, ErrIncomingExists) {
		t.Fatalf("err = %v, want ErrIncomingExists", err)
	}
}

func TestRequestToUnknownPlayer(t *testing.T) {
	svc, _ := newTestService()

	_, _, err := svc.SendRequest(context.Background(), "u1", "nobody")
	if !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestSearchSkipsYourself(t *testing.T) {
	svc, _ := newTestService()

	players, err := svc.Search(context.Background(), "u2", "ole")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(players) != 1 || players[0].Nickname != "oleg" {
		t.Fatalf("players = %+v, want only oleg", players)
	}
}

func TestSearchNeedsTwoCharacters(t *testing.T) {
	svc, _ := newTestService()

	_, err := svc.Search(context.Background(), "u1", " o ")
	if !errors.Is(err, ErrSearchTooShort) {
		t.Fatalf("err = %v, want ErrSearchTooShort", err)
	}
}

func TestIncomingRequests(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	for _, r := range [][2]string{{"u1", "olesya"}, {"u3", "olesya"}, {"u1", "oleg"}} {
		if _, _, err := svc.SendRequest(ctx, r[0], r[1]); err != nil {
			t.Fatalf("send %v: %v", r, err)
		}
	}

	requests, err := svc.IncomingRequests(ctx, "u2")
	if err != nil {
		t.Fatalf("incoming: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %+v, want 2 (from misha and oleg)", requests)
	}
	for _, r := range requests {
		if r.From.Nickname != "misha" && r.From.Nickname != "oleg" {
			t.Fatalf("unexpected request from %q", r.From.Nickname)
		}
	}
}

func TestAcceptRequest(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("send: %v", err)
	}

	if err := svc.Accept(ctx, "u2", "u1"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if requests, _ := svc.IncomingRequests(ctx, "u2"); len(requests) != 0 {
		t.Fatalf("accepted request is still incoming: %+v", requests)
	}
	// тепер вони друзі: новий запит у будь-якому напрямку відхиляється
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); !errors.Is(err, ErrAlreadyFriends) {
		t.Fatalf("err = %v, want ErrAlreadyFriends", err)
	}
	if _, _, err := svc.SendRequest(ctx, "u2", "misha"); !errors.Is(err, ErrAlreadyFriends) {
		t.Fatalf("err = %v, want ErrAlreadyFriends", err)
	}
	// прийняти вдруге не можна
	if err := svc.Accept(ctx, "u2", "u1"); !errors.Is(err, ErrNoRequest) {
		t.Fatalf("second accept err = %v, want ErrNoRequest", err)
	}
}

func TestSenderCannotAcceptOwnRequest(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("send: %v", err)
	}

	err := svc.Accept(ctx, "u1", "u2")
	if !errors.Is(err, ErrNoRequest) || !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNoRequest", err)
	}
}

func TestDeclineAllowsNewRequestLater(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("send: %v", err)
	}

	if err := svc.Decline(ctx, "u2", "u1"); err != nil {
		t.Fatalf("decline: %v", err)
	}
	if requests, _ := svc.IncomingRequests(ctx, "u2"); len(requests) != 0 {
		t.Fatalf("declined request is still incoming: %+v", requests)
	}
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("request after decline: %v", err)
	}
}

func TestDeclineUnknownRequest(t *testing.T) {
	svc, _ := newTestService()

	if err := svc.Decline(context.Background(), "u2", "u1"); !errors.Is(err, ErrNoRequest) {
		t.Fatalf("err = %v, want ErrNoRequest", err)
	}
}

func TestFriendListShowsAcceptedFriendsWithTheirPets(t *testing.T) {
	svc, repo, _ := newTestServiceWithRepo()
	ctx := context.Background()
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for _, r := range []Relation{
		{From: "u1", To: "u2", Status: StatusAccepted, CreatedAt: now}, // друг з улюбленцем
		{From: "u3", To: "u1", Status: StatusAccepted, CreatedAt: now}, // друг без улюбленця, запит був від нього
		{From: "u1", To: "u4", Status: StatusPending, CreatedAt: now},  // ще не друг
	} {
		if err := repo.Create(ctx, r); err != nil {
			t.Fatalf("create relation: %v", err)
		}
	}

	friends, err := svc.FriendList(ctx, "u1")
	if err != nil {
		t.Fatalf("friend list: %v", err)
	}
	if len(friends) != 2 {
		t.Fatalf("friends = %+v, want 2", friends)
	}
	// за алфавітом: oleg, olesya
	if friends[0].Nickname != "oleg" || friends[0].Pet != nil {
		t.Fatalf("first friend = %+v, want oleg without pet", friends[0])
	}
	if friends[1].Nickname != "olesya" || friends[1].Pet == nil || friends[1].Pet.Name != "Bublyk" || friends[1].Pet.Mood != 15 {
		t.Fatalf("second friend = %+v, want olesya with Bublyk", friends[1])
	}
}

func TestFriendListAfterAccept(t *testing.T) {
	svc, _ := newTestService()
	ctx := context.Background()
	if _, _, err := svc.SendRequest(ctx, "u1", "olesya"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if friends, _ := svc.FriendList(ctx, "u1"); len(friends) != 0 {
		t.Fatalf("pending request must not be in the friend list: %+v", friends)
	}
	if err := svc.Accept(ctx, "u2", "u1"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	// дружба видна обом
	for _, user := range []string{"u1", "u2"} {
		if friends, _ := svc.FriendList(ctx, user); len(friends) != 1 {
			t.Fatalf("friends of %s = %+v, want 1", user, friends)
		}
	}
}

func TestFriendListIsEmptyWithoutFriends(t *testing.T) {
	svc, _ := newTestService()

	friends, err := svc.FriendList(context.Background(), "u1")
	if err != nil {
		t.Fatalf("friend list: %v", err)
	}
	if len(friends) != 0 {
		t.Fatalf("friends = %+v, want none", friends)
	}
}

func TestAreFriends(t *testing.T) {
	svc, repo, _ := newTestServiceWithRepo()
	ctx := context.Background()
	if err := repo.Create(ctx, Relation{From: "u1", To: "u2", Status: StatusAccepted}); err != nil {
		t.Fatalf("create relation: %v", err)
	}
	if err := repo.Create(ctx, Relation{From: "u1", To: "u3", Status: StatusPending}); err != nil {
		t.Fatalf("create relation: %v", err)
	}

	if ok, _ := svc.AreFriends(ctx, "u2", "u1"); !ok {
		t.Fatalf("u1 and u2 should be friends")
	}
	if ok, _ := svc.AreFriends(ctx, "u1", "u3"); ok {
		t.Fatalf("pending request is not a friendship")
	}
}
