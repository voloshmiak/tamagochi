package realtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

// fakeFriends — дружба, яку тест може розірвати посеред з'єднання
type fakeFriends struct {
	mu      sync.Mutex
	friends map[[2]string]bool
}

func (f *fakeFriends) CanView(_ context.Context, viewer, owner string) (bool, error) {
	if viewer == owner {
		return true, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.friends[[2]string{viewer, owner}] || f.friends[[2]string{owner, viewer}], nil
}

func (f *fakeFriends) unfriend(a, b string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.friends, [2]string{a, b})
	delete(f.friends, [2]string{b, a})
}

func newFriendsInstance(t *testing.T, broker Broker, access AccessChecker, recheck time.Duration, userID string) *httptest.Server {
	t.Helper()
	hub := NewHub(broker)
	t.Cleanup(hub.Close)
	ws := NewHandler(hub, access, nil)
	ws.Recheck = recheck
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws.ServeHTTP(w, r.WithContext(httpx.WithUserID(r.Context(), userID)))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func subscribeTo(t *testing.T, ctx context.Context, conn *websocket.Conn, topic string) Message {
	t.Helper()
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"subscribe","topic":"`+topic+`"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	return readMessage(t, ctx, conn)
}

// FR-SOC-04: друг підписується на pet:{id}, подія з іншого екземпляра API доходить ≤ 1 с
func TestFriendSeesPetUpdateWithinOneSecond(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	broker := NewMemoryBroker()
	access := &fakeFriends{friends: map[[2]string]bool{{"misha", "olesya"}: true}}
	_ = newFriendsInstance(t, broker, access, time.Minute, "olesya") // екземпляр, де діє власниця
	srv := newFriendsInstance(t, broker, access, time.Minute, "misha")

	conn := dial(t, ctx, srv)
	readMessage(t, ctx, conn) // subscribed на власного улюбленця
	if m := subscribeTo(t, ctx, conn, PetTopic("olesya")); m.Type != TypeSubscribed {
		t.Fatalf("friend subscribe: %+v", m)
	}

	start := time.Now()
	PublishJSON(ctx, broker, PetTopic("olesya"), Message{Type: TypePetUpdated, Data: map[string]string{"name": "Bublyk"}})
	m := readMessage(t, ctx, conn)
	took := time.Since(start)

	if m.Type != TypePetUpdated || m.Topic != PetTopic("olesya") {
		t.Fatalf("message = %+v, want pet.updated from pet:olesya", m)
	}
	if took > time.Second {
		t.Fatalf("delivery took %v, want ≤ 1s", took)
	}
	t.Logf("delivered in %v", took)
}

func TestNonFriendCannotSubscribe(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	access := &fakeFriends{friends: map[[2]string]bool{}}
	srv := newFriendsInstance(t, NewMemoryBroker(), access, time.Minute, "misha")
	conn := dial(t, ctx, srv)
	readMessage(t, ctx, conn)

	m := subscribeTo(t, ctx, conn, PetTopic("olesya"))
	if m.Type != TypeError {
		t.Fatalf("message = %+v, want error", m)
	}
}

// Після розриву дружби (чи блокування) підписка знімається під час повторної перевірки
func TestSubscriptionDroppedAfterUnfriend(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	broker := NewMemoryBroker()
	access := &fakeFriends{friends: map[[2]string]bool{{"misha", "olesya"}: true}}
	srv := newFriendsInstance(t, broker, access, 50*time.Millisecond, "misha")
	conn := dial(t, ctx, srv)
	readMessage(t, ctx, conn)
	if m := subscribeTo(t, ctx, conn, PetTopic("olesya")); m.Type != TypeSubscribed {
		t.Fatalf("subscribe: %+v", m)
	}

	access.unfriend("misha", "olesya")
	m := readMessage(t, ctx, conn)
	if m.Type != TypeError {
		t.Fatalf("message = %+v, want forbidden error", m)
	}

	// подальші події цього улюбленця вже не приходять
	PublishJSON(ctx, broker, PetTopic("olesya"), Message{Type: TypePetUpdated, Data: "x"})
	short, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()
	if _, data, err := conn.Read(short); err == nil {
		t.Fatalf("got message after unfriend: %s", data)
	}
}
