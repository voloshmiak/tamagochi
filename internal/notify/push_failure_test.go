package notify

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/SherClockHolmes/webpush-go"

	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/ratelimit"
)

// NFR-REL-03: гра працює без сервісу push. Збій push-сервісу не втрачає ліміт сповіщень,
// не ламає інших пристроїв гравця і повертає помилку лише для повтору задачі у воркері.

// noon — 12:00 UTC: поза тихими годинами за замовчуванням (23:00–08:00).
var noon = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type fakeSender struct {
	mu   sync.Mutex
	errs map[string]error // endpoint → помилка
	sent []string
}

func (s *fakeSender) Send(_ context.Context, sub Subscription, _ Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.errs[sub.Endpoint]; err != nil {
		return err
	}
	s.sent = append(s.sent, sub.Endpoint)
	return nil
}

type pushFixture struct {
	svc     *Service
	subs    *MemorySubscriptions
	counter *ratelimit.Memory
	sender  *fakeSender
}

func newPushFixture(t *testing.T, endpoints ...string) *pushFixture {
	t.Helper()
	clk := clock.NewManual(noon)
	f := &pushFixture{
		subs:    NewMemorySubscriptions(),
		counter: ratelimit.NewMemory(clk),
		sender:  &fakeSender{errs: map[string]error{}},
	}
	f.svc = NewService(Deps{
		Subscriptions: f.subs,
		Preferences:   NewMemoryPreferences(),
		Counter:       f.counter,
		Sender:        f.sender,
		Clock:         clk,
		PublicKey:     "test-key",
	})
	for _, e := range endpoints {
		if err := f.svc.Subscribe(context.Background(), Subscription{UserID: "u1", Endpoint: e, P256dh: "p", Auth: "a"}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *pushFixture) used(t *testing.T) int {
	t.Helper()
	w, _ := f.counter.Get(context.Background(), dailyKey("u1", "2026-01-01"))
	return w.Count
}

func lowStat() Notification { return LowStat("u1", "uk", "Bublyk", "satiety") }

func TestDeliver_PushServiceDown(t *testing.T) {
	f := newPushFixture(t, "https://push.test/a")
	f.sender.errs["https://push.test/a"] = errors.New("push service unavailable")

	res, err := f.svc.Deliver(context.Background(), lowStat())
	if err == nil || res != "" {
		t.Fatalf("Deliver = %q, %v; want an error so the worker retries", res, err)
	}
	// Невдала спроба не з'їдає денний ліміт у 5 сповіщень (FR-NOT-05).
	if n := f.used(t); n != 0 {
		t.Errorf("daily counter = %d after a failed push, want 0", n)
	}
	// Підписку не видалено: сервіс може повернутися.
	if subs, _ := f.subs.ByUser(context.Background(), "u1"); len(subs) != 1 {
		t.Errorf("subscriptions = %d, want the subscription kept", len(subs))
	}
}

func TestDeliver_OneDeviceDownOthersStillGetIt(t *testing.T) {
	f := newPushFixture(t, "https://push.test/laptop", "https://push.test/phone")
	f.sender.errs["https://push.test/laptop"] = errors.New("timeout")

	res, err := f.svc.Deliver(context.Background(), lowStat())
	if err != nil || res != ResultSent {
		t.Fatalf("Deliver = %q, %v; want sent", res, err)
	}
	if len(f.sender.sent) != 1 || f.sender.sent[0] != "https://push.test/phone" {
		t.Errorf("sent to %v, want the phone", f.sender.sent)
	}
	if n := f.used(t); n != 1 {
		t.Errorf("daily counter = %d, want 1", n)
	}
}

func TestDeliver_GoneSubscriptionIsRemoved(t *testing.T) {
	f := newPushFixture(t, "https://push.test/old", "https://push.test/new")
	f.sender.errs["https://push.test/old"] = ErrGone

	if res, err := f.svc.Deliver(context.Background(), lowStat()); err != nil || res != ResultSent {
		t.Fatalf("Deliver = %q, %v", res, err)
	}
	subs, _ := f.subs.ByUser(context.Background(), "u1")
	if len(subs) != 1 || subs[0].Endpoint != "https://push.test/new" {
		t.Errorf("subscriptions = %v, want only the live one", subs)
	}
}

func TestDeliver_NoDevicesIsNotAnError(t *testing.T) {
	f := newPushFixture(t)
	res, err := f.svc.Deliver(context.Background(), lowStat())
	if err != nil || res != ResultNoDevices {
		t.Fatalf("Deliver = %q, %v; want no_devices", res, err)
	}
	if n := f.used(t); n != 0 {
		t.Errorf("daily counter = %d, want 0", n)
	}
}

func TestSubscribe_WithoutVAPIDKeys(t *testing.T) {
	svc := NewService(Deps{Subscriptions: NewMemorySubscriptions(), Clock: clock.NewManual(noon)})
	err := svc.Subscribe(context.Background(), Subscription{UserID: "u1", Endpoint: "https://push.test/a", P256dh: "p", Auth: "a"})
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured (409) instead of a crash", err)
	}
}

func TestLogSender(t *testing.T) {
	if err := (LogSender{}).Send(context.Background(), Subscription{}, lowStat()); err != nil {
		t.Fatal(err)
	}
}

// browserSubscription створює підписку з дійсними ключами, як PushManager.subscribe у браузері.
func browserSubscription(t *testing.T, endpoint string) Subscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	enc := base64.RawURLEncoding.EncodeToString
	return Subscription{UserID: "u1", Endpoint: endpoint, P256dh: enc(key.PublicKey().Bytes()), Auth: enc(secret)}
}

func newWebPushSender(t *testing.T) WebPushSender {
	t.Helper()
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	return WebPushSender{PublicKey: pub, PrivateKey: priv, Subject: "mailto:test@tamagochi.test"}
}

func TestWebPushSender_PushServiceAnswers(t *testing.T) {
	tests := []struct {
		status  int
		wantErr error
		ok      bool
	}{
		{http.StatusCreated, nil, true},
		{http.StatusGone, ErrGone, false},
		{http.StatusNotFound, ErrGone, false},
		{http.StatusServiceUnavailable, nil, false},
		{http.StatusTooManyRequests, nil, false},
	}
	for _, tt := range tests {
		var got *http.Request
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r
			w.WriteHeader(tt.status)
		}))
		err := newWebPushSender(t).Send(context.Background(), browserSubscription(t, srv.URL+"/push/abc"), lowStat())
		srv.Close()
		switch {
		case tt.ok && err != nil:
			t.Errorf("%d: unexpected error %v", tt.status, err)
		case !tt.ok && err == nil:
			t.Errorf("%d: want an error", tt.status)
		case tt.wantErr != nil && !errors.Is(err, tt.wantErr):
			t.Errorf("%d: err = %v, want %v", tt.status, err, tt.wantErr)
		}
		// Тіло зашифроване, а запит підписаний VAPID — push-сервіс не бачить тексту сповіщення.
		if got == nil || got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("Authorization") == "" {
			t.Errorf("%d: request was not an encrypted VAPID push: %v", tt.status, got.Header)
		}
	}
}

func TestWebPushSender_Unreachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	err = newWebPushSender(t).Send(context.Background(), browserSubscription(t, "http://"+addr+"/push"), lowStat())
	if err == nil || errors.Is(err, ErrGone) {
		t.Fatalf("err = %v, want a temporary error (not gone)", err)
	}
}
