package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// Регресійні заміри затримки подій реального часу в CI: увесь API в одному процесі, брокер у пам'яті.
// Справжні заміри на стенді з Redis, двома репліками API і Caddy — tests/realtime (docs/testing/realtime-latency.md).

type wsConn struct {
	t      *testing.T
	conn   *websocket.Conn
	events chan wsEvent
}

type wsEvent struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
	at   time.Time
}

func (c *apiClient) dialWS() *wsConn {
	c.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	c.t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(c.base, "http")+"/api/v1/ws", &websocket.DialOptions{
		HTTPClient: c.http,
		HTTPHeader: http.Header{"Origin": {"http://app.test"}},
	})
	if err != nil {
		c.t.Fatalf("websocket: %v", err)
	}
	c.t.Cleanup(func() { conn.CloseNow() })
	w := &wsConn{t: c.t, conn: conn, events: make(chan wsEvent, 256)}
	go func() {
		defer close(w.events)
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var e wsEvent
			if json.Unmarshal(data, &e) == nil {
				e.at = time.Now()
				w.events <- e
			}
		}
	}()
	return w
}

func (w *wsConn) next(within time.Duration, match func(wsEvent) bool) wsEvent {
	w.t.Helper()
	timeout := time.After(within)
	for {
		select {
		case e, ok := <-w.events:
			if !ok {
				w.t.Fatal("websocket closed")
			}
			if e.Type == "error" {
				w.t.Fatalf("server error: %s", e.Data)
			}
			if match(e) {
				return e
			}
		case <-timeout:
			w.t.Fatalf("no matching websocket event within %v", within)
		}
	}
}

func (w *wsConn) subscribe(topic string) {
	w.t.Helper()
	b, _ := json.Marshal(map[string]string{"type": "subscribe", "topic": topic})
	if err := w.conn.Write(context.Background(), websocket.MessageText, b); err != nil {
		w.t.Fatal(err)
	}
	w.next(2*time.Second, func(e wsEvent) bool { return e.Type == "subscribed" && strings.Contains(string(e.Data), topic) })
}

func p95(values []time.Duration) time.Duration {
	s := slices.Clone(values)
	slices.Sort(s)
	return s[(len(s)*95+99)/100-1]
}

// TC-PERF-03-01: зміна улюбленця друга доходить до WebSocket ≤ 1 с (NFR-PERF-03, FR-SOC-04).
func TestLatency_FriendPetUpdate(t *testing.T) {
	observer, _, _ := newAPI(t)
	observer.signUp("watcher")

	const owners = 5
	var latencies []time.Duration
	ws := observer.dialWS()
	type owner struct {
		api   *apiClient
		petID string
	}
	var list []owner
	for i := range owners {
		o := observer.session()
		o.signUp(fmt.Sprintf("owner%d", i))
		petID := o.send("GET", "/api/v1/pets/me", "").body["id"].(string)
		o.send("POST", "/api/v1/friends/requests", `{"nickname":"watcher"}`).want(t, http.StatusCreated, "friend request")
		ownerID := o.send("GET", "/api/v1/me", "").body["id"].(string)
		observer.send("POST", "/api/v1/friends/requests/"+ownerID+"/accept", "").want(t, http.StatusNoContent, "accept")
		ws.subscribe("pet:" + ownerID)
		list = append(list, owner{o, petID})
	}

	for _, action := range []string{"feed", "play", "sleep", "wash"} {
		for _, o := range list {
			start := time.Now()
			o.api.send("POST", "/api/v1/pets/me/actions", `{"action":"`+action+`"}`).want(t, http.StatusOK, action)
			e := ws.next(2*time.Second, func(e wsEvent) bool {
				return e.Type == "pet.updated" && strings.Contains(string(e.Data), `"id":"`+o.petID+`"`)
			})
			latencies = append(latencies, e.at.Sub(start))
		}
	}
	worst := slices.Max(latencies)
	t.Logf("friend pet update: %d samples, p95 %v, max %v", len(latencies), p95(latencies), worst)
	if worst > time.Second {
		t.Errorf("slowest friend pet update took %v, NFR-PERF-03 requires ≤ 1 s", worst)
	}
}

// TC-PERF-03-02: чужий (не друг) улюбленець недоступний для підписки — заміри не «підглядають» за всіма.
func TestLatency_StrangerCannotSubscribe(t *testing.T) {
	observer, _, _ := newAPI(t)
	observer.signUp("watcher")
	stranger := observer.session()
	stranger.signUp("stranger")
	id := stranger.send("GET", "/api/v1/me", "").body["id"].(string)

	ws := observer.dialWS()
	b, _ := json.Marshal(map[string]string{"type": "subscribe", "topic": "pet:" + id})
	_ = ws.conn.Write(context.Background(), websocket.MessageText, b)
	select {
	case e := <-ws.events:
		for e.Type == "subscribed" && !strings.Contains(string(e.Data), id) {
			e = <-ws.events // підтвердження підписки на власного улюбленця
		}
		if e.Type != "error" || !strings.Contains(string(e.Data), "forbidden") {
			t.Fatalf("subscribing to a stranger's pet: %s %s, want forbidden", e.Type, e.Data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no answer to subscribe")
	}
}
