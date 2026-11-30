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

type fakeNotifier struct {
	sent []string
}

func (n *fakeNotifier) FriendRequest(_ context.Context, from, to string) {
	n.sent = append(n.sent, from+"->"+to)
}

func newTestService() (*Service, *fakeNotifier) {
	users := fakeUsers{players: []Player{
		{ID: "u1", Nickname: "misha"},
		{ID: "u2", Nickname: "olesya"},
		{ID: "u3", Nickname: "oleg"},
	}}
	n := &fakeNotifier{}
	c := clock.NewManual(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	return NewService(NewMemoryRepository(), users, n, c), n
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
