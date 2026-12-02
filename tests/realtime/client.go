package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// player — гравець з власними cookie, як окремий браузер.
type player struct {
	nickname string
	id       string
	base     string
	origin   string
	http     *http.Client
}

func newPlayer(base, origin, nickname string, insecure bool) *player {
	jar, _ := cookiejar.New(nil)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if insecure {
		// локальний Caddy видає сертифікат власного CA (tls internal)
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // лише для локального стенду, вмикається прапорцем
	}
	return &player{
		nickname: nickname,
		base:     strings.TrimRight(base, "/"),
		origin:   origin,
		http:     &http.Client{Jar: jar, Transport: tr, Timeout: 15 * time.Second},
	}
}

func (p *player) do(method, path string, body any, out any) (int, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, p.base+"/api/v1"+path, rd)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

// signUp реєструє гравця, входить і створює улюбленця.
func (p *player) signUp(password string) error {
	email := p.nickname + "@latency.test"
	if _, err := p.do("POST", "/auth/register", map[string]string{"email": email, "password": password, "nickname": p.nickname}, nil); err != nil {
		return err
	}
	var me struct {
		ID string `json:"id"`
	}
	if _, err := p.do("POST", "/auth/login", map[string]string{"email": email, "password": password}, &me); err != nil {
		return err
	}
	p.id = me.ID
	_, err := p.do("POST", "/pets", map[string]string{"name": "Pet" + p.nickname[len(p.nickname)-4:], "appearance": "cat"}, nil)
	return err
}

func (p *player) befriend(other *player) error {
	if _, err := p.do("POST", "/friends/requests", map[string]string{"nickname": other.nickname}, nil); err != nil {
		return err
	}
	_, err := other.do("POST", "/friends/requests/"+p.id+"/accept", nil, nil)
	return err
}

// event — повідомлення з WebSocket і момент, коли клієнт його отримав.
type event struct {
	Type  string          `json:"type"`
	Topic string          `json:"topic"`
	Data  json.RawMessage `json:"data"`
	At    time.Time       `json:"-"`
}

// stream — WebSocket гравця: усі повідомлення з часом отримання.
type stream struct {
	conn   *websocket.Conn
	events chan event
	mu     sync.Mutex
}

func (p *player) openStream(ctx context.Context) (*stream, error) {
	wsURL := "ws" + strings.TrimPrefix(p.base, "http") + "/api/v1/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		HTTPClient: p.http,
		HTTPHeader: http.Header{"Origin": {p.origin}},
	})
	if err != nil {
		return nil, fmt.Errorf("websocket: %w", err)
	}
	conn.SetReadLimit(1 << 20)
	s := &stream{conn: conn, events: make(chan event, 4096)}
	go func() {
		defer close(s.events)
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			now := time.Now()
			var e event
			if json.Unmarshal(data, &e) == nil {
				e.At = now
				s.events <- e
			}
		}
	}()
	return s, nil
}

func (s *stream) send(ctx context.Context, v any) error {
	b, _ := json.Marshal(v)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.Write(ctx, websocket.MessageText, b)
}

// subscribe підписується на канал і чекає підтвердження сервера.
func (s *stream) subscribe(ctx context.Context, topic string) error {
	if err := s.send(ctx, map[string]string{"type": "subscribe", "topic": topic}); err != nil {
		return err
	}
	_, err := s.next(5*time.Second, func(e event) bool {
		if e.Type == "error" {
			return true
		}
		return e.Type == "subscribed" && strings.Contains(string(e.Data), topic)
	})
	return err
}

// next повертає першу подію, що задовольняє умову; решту пропускає.
func (s *stream) next(within time.Duration, match func(event) bool) (event, error) {
	timeout := time.After(within)
	for {
		select {
		case e, ok := <-s.events:
			if !ok {
				return event{}, fmt.Errorf("websocket closed")
			}
			if e.Type == "error" {
				return e, fmt.Errorf("server error: %s", e.Data)
			}
			if match(e) {
				return e, nil
			}
		case <-timeout:
			return event{}, fmt.Errorf("no matching event within %v", within)
		}
	}
}

func (s *stream) close() { _ = s.conn.Close(websocket.StatusNormalClosure, "") }
