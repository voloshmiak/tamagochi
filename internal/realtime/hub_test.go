package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

// newInstance імітує один екземпляр API: свій хаб і свій HTTP-сервер,
// але спільний брокер (у продакшні — той самий Redis).
func newInstance(t *testing.T, broker Broker, userID string) *httptest.Server {
	t.Helper()
	hub := NewHub(broker)
	t.Cleanup(hub.Close)
	ws := NewHandler(hub, OwnerOnly{}, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws.ServeHTTP(w, r.WithContext(httpx.WithUserID(r.Context(), userID)))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func dial(t *testing.T, ctx context.Context, srv *httptest.Server) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func readMessage(t *testing.T, ctx context.Context, conn *websocket.Conn) Message {
	t.Helper()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var m Message
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return m
}

func TestEventFromOneInstanceReachesClientOfAnother(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	broker := NewMemoryBroker()
	_ = newInstance(t, broker, "user-1") // екземпляр A — сюди клієнт не підключений
	instanceB := newInstance(t, broker, "user-1")

	conn := dial(t, ctx, instanceB)
	if m := readMessage(t, ctx, conn); m.Type != TypeSubscribed {
		t.Fatalf("first message = %q, want %q", m.Type, TypeSubscribed)
	}

	// екземпляр A публікує подію так само, як це робить petPublisher після дії
	PublishJSON(ctx, broker, PetTopic("user-1"), Message{Type: TypePetUpdated, Data: map[string]string{"name": "Bublyk"}})

	m := readMessage(t, ctx, conn)
	if m.Type != TypePetUpdated {
		t.Fatalf("message type = %q, want %q", m.Type, TypePetUpdated)
	}
}

func TestCannotSubscribeToSomeoneElsesPet(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	srv := newInstance(t, NewMemoryBroker(), "user-1")
	conn := dial(t, ctx, srv)
	readMessage(t, ctx, conn) // subscribed на власного улюбленця

	err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"subscribe","topic":"pet:user-2"}`))
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if m := readMessage(t, ctx, conn); m.Type != TypeError {
		t.Fatalf("message type = %q, want %q", m.Type, TypeError)
	}
}

func TestHubUnsubscribesWhenLastClientLeaves(t *testing.T) {
	hub := NewHub(NewMemoryBroker())
	a, b := NewClient(), NewClient()

	hub.Join("pet:1", a)
	hub.Join("pet:1", b)
	hub.Leave("pet:1", a)
	if len(hub.topics) != 1 {
		t.Fatalf("topic removed while a client is still subscribed")
	}
	hub.LeaveAll(b)
	if len(hub.topics) != 0 {
		t.Fatalf("topics = %d, want 0", len(hub.topics))
	}
}
