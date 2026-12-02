package app

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/voloshmiak/tamagochi/internal/config"
)

// NFR-REL-03: гра працює без LLM і без сервісу push.
//
// Системний тест піднімає весь API разом із воркером pet-engine (черга в пам'яті), але:
//   - LLM налаштована як локальна модель на адресі, де ніхто не слухає (VM з моделлю вимкнена);
//   - гравець підписаний на push, а push-сервіс за адресою підписки недоступний.
//
// Гравці проходять повний сценарій гри через REST і WebSocket, як фронтенд.

// deadAddr повертає адресу закритого порту на цій машині: з'єднання з нею одразу відхиляється.
func deadAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

// pushKeys — ключі підписки, як їх видає PushManager.subscribe у браузері.
func pushKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	enc := base64.RawURLEncoding.EncodeToString
	return enc(key.PublicKey().Bytes()), enc(secret)
}

func (c *apiClient) signUp(nickname string) (id string) {
	c.t.Helper()
	email := nickname + "@play.test"
	c.send("POST", "/api/v1/auth/register", fmt.Sprintf(`{"email":%q,"password":"secret123","nickname":%q}`, email, nickname)).
		want(c.t, http.StatusCreated, "register "+nickname)
	c.send("POST", "/api/v1/auth/login", fmt.Sprintf(`{"email":%q,"password":"secret123"}`, email)).
		want(c.t, http.StatusOK, "login "+nickname)
	c.send("POST", "/api/v1/pets", `{"name":"Pet`+nickname+`","appearance":"cat"}`).
		want(c.t, http.StatusCreated, "create pet for "+nickname)
	return c.send("GET", "/api/v1/me", "").body["id"].(string)
}

// openWS відкриває WebSocket гравця й повертає канал повідомлень з його каналу pet:<id>.
func (c *apiClient) openWS() <-chan map[string]any {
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
	out := make(chan map[string]any, 32)
	go func() {
		defer close(out)
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var msg map[string]any
			if json.Unmarshal(data, &msg) == nil {
				out <- msg
			}
		}
	}()
	return out
}

func waitMessage(t *testing.T, ch <-chan map[string]any, typ string, within time.Duration) map[string]any {
	t.Helper()
	timeout := time.After(within)
	for {
		select {
		case msg, ok := <-ch:
			if !ok {
				t.Fatalf("websocket closed before %q arrived", typ)
			}
			if msg["type"] == typ {
				data, _ := msg["data"].(map[string]any)
				return data
			}
		case <-timeout:
			t.Fatalf("no %q message within %v", typ, within)
		}
	}
}

// TC-REL-03-01: повний сценарій гри, коли LLM і push-сервіс недоступні.
func TestGameWorksWithoutLLMAndPush(t *testing.T) {
	llmAddr := deadAddr(t)
	alice, _, logs := newAPIWith(t, func(c *config.Config) {
		c.LLM = config.LLM{Provider: config.LLMLocal, BaseURL: "http://" + llmAddr + "/v1", Timeout: 2 * time.Second, DailyLimit: 30, MonthlyBudgetUSD: 20}
	})
	bob := alice.session()
	aliceID := alice.signUp("alice")
	bobID := bob.signUp("bob")

	// Аліса дозволила push, але push-сервіс за адресою підписки недоступний.
	p256dh, auth := pushKeys(t)
	alice.send("GET", "/api/v1/notifications/push-key", "").want(t, http.StatusOK, "push key")
	alice.send("POST", "/api/v1/notifications/subscriptions",
		fmt.Sprintf(`{"endpoint":"https://%s/push/alice","keys":{"p256dh":%q,"auth":%q}}`, deadAddr(t), p256dh, auth)).
		want(t, http.StatusNoContent, "subscribe to push")

	ws := alice.openWS()

	// 1. Догляд: відповідь одразу, не чекаючи LLM (NFR-PERF-05), стан приходить через WebSocket.
	start := time.Now()
	act := alice.send("POST", "/api/v1/pets/me/actions", `{"action":"feed"}`)
	took := time.Since(start)
	act.want(t, http.StatusOK, "feed")
	if took > 500*time.Millisecond {
		t.Errorf("care action took %v while the LLM is down, want an immediate answer", took)
	}
	if pet, _ := act.body["pet"].(map[string]any); pet == nil || pet["stats"] == nil {
		t.Fatalf("action body = %v", act.body)
	}
	waitMessage(t, ws, "pet.updated", 2*time.Second)

	// 2. Репліка все одно приходить — шаблонна, з іменем улюбленця (FR-LLM-04).
	line := waitMessage(t, ws, "pet.replica", 5*time.Second)
	if line["source"] != "template" || !strings.Contains(fmt.Sprint(line["text"]), "Petalice") {
		t.Errorf("replica = %v, want a template line about Petalice", line)
	}
	logs.waitFor(t, 2*time.Second, "replica from template instead of llm")

	// 3. Решта гри: інші дії, інвентар, щоденна нагорода, рейтинг.
	for _, action := range []string{"play", "sleep", "wash"} {
		alice.send("POST", "/api/v1/pets/me/actions", `{"action":"`+action+`"}`).want(t, http.StatusOK, action)
	}
	alice.send("GET", "/api/v1/inventory", "").want(t, http.StatusOK, "inventory")
	alice.send("POST", "/api/v1/inventory/daily-reward", "").want(t, http.StatusOK, "daily reward")
	board := alice.send("GET", "/api/v1/leaderboard/global", "")
	board.want(t, http.StatusOK, "leaderboard")
	if !strings.Contains(board.raw, aliceID) {
		t.Errorf("leaderboard has no points for alice: %s", board.raw)
	}

	// 4. Друзі: запит у друзі має породити push Алісі — він не доходить, але гра цього не помічає.
	bob.send("POST", "/api/v1/friends/requests", `{"nickname":"alice"}`).want(t, http.StatusCreated, "friend request")
	alice.send("POST", "/api/v1/friends/requests/"+bobID+"/accept", "").want(t, http.StatusNoContent, "accept friend")
	friends := alice.send("GET", "/api/v1/friends", "")
	friends.want(t, http.StatusOK, "friends")
	if !strings.Contains(friends.raw, bobID) {
		t.Errorf("friends = %s, want bob", friends.raw)
	}
	// Воркер справді намагався надіслати push і поставив задачу на повтор.
	logs.waitFor(t, 3*time.Second, "task failed, will retry", "task=notify:send")

	// 5. Обмін між друзями: створення, прийняття, предмети переміщено.
	offer := alice.send("POST", "/api/v1/trades", fmt.Sprintf(`{"toUserId":%q,"give":{"apple":1},"want":{"fish":1}}`, bobID))
	offer.want(t, http.StatusCreated, "trade offer")
	accepted := bob.send("POST", "/api/v1/trades/"+offer.body["id"].(string)+"/accept", "", "Idempotency-Key", "k-1")
	accepted.want(t, http.StatusOK, "accept trade")
	if accepted.body["status"] != "completed" {
		t.Errorf("trade status = %v, want completed", accepted.body["status"])
	}
	inv := alice.send("GET", "/api/v1/inventory", "")
	if items, _ := inv.body["items"].(map[string]any); items["fish"] == nil {
		t.Errorf("alice's inventory = %s, want the fish from the trade", inv.raw)
	}

	// 6. Улюбленець друга видно, сервер живий.
	alice.send("GET", "/api/v1/players/"+bobID+"/pet", "").want(t, http.StatusOK, "friend's pet")
	alice.send("GET", "/healthz", "").want(t, http.StatusOK, "healthz")
}

// TC-REL-03-02: без ключів VAPID підписатися на push не можна, але гра працює повністю.
func TestGameWorksWithoutPushConfigured(t *testing.T) {
	api, _, _ := newAPI(t)
	api.signUp("solo")
	for _, action := range []string{"feed", "play", "sleep", "wash"} {
		api.send("POST", "/api/v1/pets/me/actions", `{"action":"`+action+`"}`).want(t, http.StatusOK, action)
	}
	api.send("GET", "/api/v1/notifications/preferences", "").want(t, http.StatusOK, "notification preferences")
}
