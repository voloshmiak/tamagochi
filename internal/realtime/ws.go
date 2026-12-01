package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

const (
	TypeSubscribed = "subscribed"
	TypeError      = "error"

	pingInterval = 30 * time.Second
	writeTimeout = 10 * time.Second
	readLimit    = 1024

	// DefaultRecheck — як часто перевіряти, чи гравець ще має право на чужі канали.
	// Дружбу можуть розірвати або гравця заблокувати, поки з'єднання відкрите.
	DefaultRecheck = 30 * time.Second
	// maxForeignTopics — скільки чужих улюбленців можна слухати одночасно (захист від зловживань)
	maxForeignTopics = 100
)

// OwnerOnly дозволяє дивитися лише на власного улюбленця (тести й запуск без модуля social).
type OwnerOnly struct{}

func (OwnerOnly) CanView(_ context.Context, viewer, owner string) (bool, error) {
	return viewer == owner, nil
}

// command — повідомлення від клієнта: {"type":"subscribe","topic":"pet:<ownerId>"}
type command struct {
	Type  string `json:"type"`
	Topic string `json:"topic"`
}

type Handler struct {
	hub     *Hub
	access  AccessChecker
	origins []string
	// Recheck — період повторної перевірки доступу до чужих каналів; 0 — DefaultRecheck
	Recheck time.Duration
}

func NewHandler(hub *Hub, access AccessChecker, origins []string) *Handler {
	return &Handler{hub: hub, access: access, origins: origins, Recheck: DefaultRecheck}
}

// foreignTopics — канали чужих улюбленців, на які підписане одне з'єднання.
type foreignTopics struct {
	mu     sync.Mutex
	topics map[string]bool
}

func (f *foreignTopics) add(t string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.topics[t] && len(f.topics) >= maxForeignTopics {
		return false
	}
	f.topics[t] = true
	return true
}

func (f *foreignTopics) remove(t string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.topics, t)
}

func (f *foreignTopics) list() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.topics))
	for t := range f.topics {
		out = append(out, t)
	}
	return out
}

// ServeHTTP обробляє GET /api/v1/ws. Користувач уже перевірений middleware Authenticate.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID := httpx.UserID(r.Context())

	// http.Server має ReadTimeout/WriteTimeout 15 с — для довгого з'єднання їх треба зняти
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.origins})
	if err != nil {
		return // Accept уже відповів клієнту помилкою
	}
	defer conn.CloseNow()
	conn.SetReadLimit(readLimit)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	client := NewClient()
	defer h.hub.LeaveAll(client)
	foreign := &foreignTopics{topics: make(map[string]bool)}

	slog.InfoContext(ctx, "websocket connected", "user", userID)
	defer slog.InfoContext(ctx, "websocket disconnected", "user", userID)

	// власного улюбленця слухаємо одразу, без окремої команди
	h.subscribe(ctx, client, foreign, userID, PetTopic(userID))

	go h.writeLoop(ctx, cancel, conn, client)
	go h.recheckLoop(ctx, client, foreign, userID)
	h.readLoop(ctx, conn, client, foreign, userID)
}

// recheckLoop періодично перевіряє доступ до чужих каналів: після блокування чи
// розриву дружби підписка знімається, а клієнт отримує {"type":"error","data":{"message":"forbidden",...}}.
func (h *Handler) recheckLoop(ctx context.Context, c *Client, foreign *foreignTopics, userID string) {
	period := h.Recheck
	if period <= 0 {
		period = DefaultRecheck
	}
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, topic := range foreign.list() {
				owner := strings.TrimPrefix(topic, "pet:")
				allowed, err := h.access.CanView(ctx, userID, owner)
				if err != nil {
					// БД тимчасово недоступна — не відписуємо, перевіримо наступного разу
					slog.WarnContext(ctx, "recheck realtime access", "user", userID, "topic", topic, "err", err)
					continue
				}
				if !allowed {
					h.hub.Leave(topic, c)
					foreign.remove(topic)
					c.trySend(encode(TypeError, map[string]string{"message": "forbidden", "topic": topic}))
				}
			}
		}
	}
}

func (h *Handler) readLoop(ctx context.Context, conn *websocket.Conn, c *Client, foreign *foreignTopics, userID string) {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var cmd command
		if err := json.Unmarshal(data, &cmd); err != nil {
			c.trySend(encode(TypeError, map[string]string{"message": "bad message"}))
			continue
		}
		switch cmd.Type {
		case "subscribe":
			h.subscribe(ctx, c, foreign, userID, cmd.Topic)
		case "unsubscribe":
			h.hub.Leave(cmd.Topic, c)
			foreign.remove(cmd.Topic)
		default:
			c.trySend(encode(TypeError, map[string]string{"message": "unknown command"}))
		}
	}
}

func (h *Handler) writeLoop(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, c *Client) {
	defer cancel() // якщо запис зламався, readLoop теж завершиться
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-c.send:
			wctx, wcancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pctx, pcancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil {
				return
			}
		}
	}
}

// subscribe підписує клієнта на pet:<ownerId>, якщо AccessChecker дозволяє (власник або друг).
func (h *Handler) subscribe(ctx context.Context, c *Client, foreign *foreignTopics, userID, topic string) {
	if topic == LeaderboardTopic {
		h.hub.Join(topic, c)
		c.trySend(encode(TypeSubscribed, map[string]string{"topic": topic}))
		return
	}
	owner, ok := strings.CutPrefix(topic, "pet:")
	if !ok || owner == "" {
		c.trySend(encode(TypeError, map[string]string{"message": "unknown topic", "topic": topic}))
		return
	}
	allowed, err := h.access.CanView(ctx, userID, owner)
	if err != nil {
		slog.WarnContext(ctx, "check realtime access", "user", userID, "topic", topic, "err", err)
	}
	if err != nil || !allowed {
		c.trySend(encode(TypeError, map[string]string{"message": "forbidden", "topic": topic}))
		return
	}
	if owner != userID && !foreign.add(topic) {
		c.trySend(encode(TypeError, map[string]string{"message": "too many subscriptions", "topic": topic}))
		return
	}
	h.hub.Join(topic, c)
	c.trySend(encode(TypeSubscribed, map[string]string{"topic": topic}))
}

func encode(typ string, data any) []byte {
	b, _ := json.Marshal(Message{Type: typ, Data: data})
	return b
}
