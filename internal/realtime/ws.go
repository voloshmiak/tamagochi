package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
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
)

// OwnerOnly дозволяє дивитися лише на власного улюбленця.
// Коли з'явиться модуль social, його замінить перевірка дружби.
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
}

func NewHandler(hub *Hub, access AccessChecker, origins []string) *Handler {
	return &Handler{hub: hub, access: access, origins: origins}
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

	slog.InfoContext(ctx, "websocket connected", "user", userID)
	defer slog.InfoContext(ctx, "websocket disconnected", "user", userID)

	// власного улюбленця слухаємо одразу, без окремої команди
	h.subscribe(ctx, client, userID, PetTopic(userID))

	go h.writeLoop(ctx, cancel, conn, client)
	h.readLoop(ctx, conn, client, userID)
}

func (h *Handler) readLoop(ctx context.Context, conn *websocket.Conn, c *Client, userID string) {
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
			h.subscribe(ctx, c, userID, cmd.Topic)
		case "unsubscribe":
			h.hub.Leave(cmd.Topic, c)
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

func (h *Handler) subscribe(ctx context.Context, c *Client, userID, topic string) {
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
	h.hub.Join(topic, c)
	c.trySend(encode(TypeSubscribed, map[string]string{"topic": topic}))
}

func encode(typ string, data any) []byte {
	b, _ := json.Marshal(Message{Type: typ, Data: data})
	return b
}
