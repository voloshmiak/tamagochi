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
