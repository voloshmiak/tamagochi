package trade

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/api/oapi"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

// HTTP-рівень обміну: статуси, тіла відповідей і нікнейми учасників.

type names map[string]string

func (n names) Nickname(_ context.Context, id string) (string, error) {
	if id == "broken" {
		return "", errors.New("db down")
	}
	return n[id], nil // видалений гравець — порожній нікнейм
}

func newHandler(t *testing.T) (*Handler, *fixture) {
	t.Helper()
	f := newFixture(t)
	return NewHandler(f.svc, names{alice: "Alice", bob: "Bob"}), f
}

func as(user string, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	return r.WithContext(httpx.WithUserID(r.Context(), user))
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return v
}

func TestHandler_CreateOffer(t *testing.T) {
	h, _ := newHandler(t)

	w := httptest.NewRecorder()
	h.CreateTradeOffer(w, as(alice, `{"toUserId":"bob","give":{"apple":2},"want":{"fish":1}}`))
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s, want 201", w.Code, w.Body)
	}
	o := decode[oapi.TradeOffer](t, w)
	if o.From != (oapi.TradeParty{Id: alice, Nickname: "Alice"}) || o.To.Nickname != "Bob" {
		t.Errorf("parties = %+v / %+v", o.From, o.To)
	}
	if o.Status != "pending" || o.Give["apple"] != 2 || o.Want["fish"] != 1 || o.ClosedAt != nil || o.FailReason != nil {
		t.Errorf("offer = %+v", o)
	}
	if !o.ExpiresAt.Equal(o.CreatedAt.Add(24 * time.Hour)) {
		t.Errorf("expiresAt = %v, want createdAt + 24h", o.ExpiresAt)
	}
}

func TestHandler_CreateOffer_Errors(t *testing.T) {
	h, _ := newHandler(t)
	tests := []struct {
		name, body string
		status     int
	}{
		{"not friends", `{"toUserId":"carol","give":{"apple":1},"want":{}}`, http.StatusForbidden},
		{"not enough items", `{"toUserId":"bob","give":{"apple":50},"want":{}}`, http.StatusConflict},
		{"unknown item", `{"toUserId":"bob","give":{"sword":1},"want":{}}`, http.StatusBadRequest},
		{"empty offer", `{"toUserId":"bob","give":{},"want":{}}`, http.StatusBadRequest},
		{"malformed JSON", `{"toUserId":`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		w := httptest.NewRecorder()
		h.CreateTradeOffer(w, as(alice, tt.body))
		if w.Code != tt.status {
			t.Errorf("%s: %d %s, want %d", tt.name, w.Code, w.Body, tt.status)
		}
	}
}

func TestHandler_AcceptWithIdempotencyKey(t *testing.T) {
	h, f := newHandler(t)
	o := f.offer(t)
	key := "4f1c-key"

	for i := range 2 { // другий запит — мережевий повтор
		w := httptest.NewRecorder()
		h.AcceptTradeOffer(w, as(bob, ""), o.ID, oapi.AcceptTradeOfferParams{IdempotencyKey: &key})
		got := decode[oapi.TradeOffer](t, w)
		if w.Code != http.StatusOK || got.Status != "completed" || got.ClosedAt == nil {
			t.Fatalf("accept #%d = %d %+v, want 200 completed", i+1, w.Code, got)
		}
	}
	f.assertItems(t, bob, map[string]int{"fish": 2, "apple": 2})
}

func TestHandler_AcceptFailedIs422(t *testing.T) {
	h, f := newHandler(t)
	o := f.offer(t)
	f.friends.set(alice, bob, false)

	w := httptest.NewRecorder()
	h.AcceptTradeOffer(w, as(bob, ""), o.ID, oapi.AcceptTradeOfferParams{})
	if w.Code != http.StatusUnprocessableEntity || decode[oapi.Error](t, w).Error != "unprocessable" {
		t.Fatalf("accept after unfriending = %d %s, want 422", w.Code, w.Body)
	}
}

func TestHandler_AnswerErrors(t *testing.T) {
	h, f := newHandler(t)
	o := f.offer(t)

	w := httptest.NewRecorder()
	h.AcceptTradeOffer(w, as(alice, ""), o.ID, oapi.AcceptTradeOfferParams{})
	if w.Code != http.StatusForbidden {
		t.Errorf("initiator accepting = %d, want 403", w.Code)
	}
	w = httptest.NewRecorder()
	h.DeclineTradeOffer(w, as(carol, ""), o.ID)
	if w.Code != http.StatusNotFound {
		t.Errorf("outsider declining = %d, want 404", w.Code)
	}
	w = httptest.NewRecorder()
	h.CancelTradeOffer(w, as(alice, ""), "missing")
	if w.Code != http.StatusNotFound {
		t.Errorf("cancel unknown offer = %d, want 404", w.Code)
	}
}

func TestHandler_DeclineAndCancel(t *testing.T) {
	h, f := newHandler(t)
	f.inv.items[alice]["apple"] = 4
	first, second := f.offer(t), f.offer(t)

	w := httptest.NewRecorder()
	h.DeclineTradeOffer(w, as(bob, ""), first.ID)
	if got := decode[oapi.TradeOffer](t, w); w.Code != http.StatusOK || got.Status != "declined" {
		t.Errorf("decline = %d %+v", w.Code, got)
	}
	w = httptest.NewRecorder()
	h.CancelTradeOffer(w, as(alice, ""), second.ID)
	if got := decode[oapi.TradeOffer](t, w); w.Code != http.StatusOK || got.Status != "cancelled" {
		t.Errorf("cancel = %d %+v", w.Code, got)
	}
	w = httptest.NewRecorder()
	h.CancelTradeOffer(w, as(alice, ""), second.ID)
	if w.Code != http.StatusConflict {
		t.Errorf("cancel twice = %d, want 409", w.Code)
	}
}

func TestHandler_Lists(t *testing.T) {
	h, f := newHandler(t)
	f.inv.items[alice]["apple"] = 4
	done, open := f.offer(t), f.offer(t)
	f.friends.set(alice, bob, false)
	_, _ = f.svc.Accept(f.ctx, bob, done.ID, "")

	w := httptest.NewRecorder()
	h.ListActiveTradeOffers(w, as(bob, ""))
	active := decode[oapi.TradeOfferList](t, w)
	if w.Code != http.StatusOK || len(active.Offers) != 1 || active.Offers[0].Id != open.ID {
		t.Errorf("active = %d %+v", w.Code, active)
	}

	w = httptest.NewRecorder()
	h.ListTradeHistory(w, as(alice, ""))
	history := decode[oapi.TradeOfferList](t, w)
	if len(history.Offers) != 1 || history.Offers[0].FailReason == nil || *history.Offers[0].FailReason != "not_friends" {
		t.Fatalf("history = %+v, want the failed offer with its reason", history)
	}

	// Порожній список — це [], а не null.
	w = httptest.NewRecorder()
	h.ListTradeHistory(w, as(carol, ""))
	if !strings.Contains(w.Body.String(), `"offers":[]`) {
		t.Errorf("empty history body = %s, want offers: []", w.Body)
	}
}

func TestHandler_DeletedPlayerHasEmptyNickname(t *testing.T) {
	f := newFixture(t)
	h := NewHandler(f.svc, names{alice: "Alice"}) // Боба видалено
	f.offer(t)
	w := httptest.NewRecorder()
	h.ListActiveTradeOffers(w, as(alice, ""))
	list := decode[oapi.TradeOfferList](t, w)
	if len(list.Offers) != 1 || list.Offers[0].To.Nickname != "" || list.Offers[0].To.Id != bob {
		t.Errorf("offers = %+v, want bob with an empty nickname", list.Offers)
	}
}

func TestHandler_NameLookupFailure(t *testing.T) {
	f := newFixture(t)
	f.friends.set(alice, "broken", true)
	h := NewHandler(f.svc, names{alice: "Alice"})
	w := httptest.NewRecorder()
	h.CreateTradeOffer(w, as(alice, `{"toUserId":"broken","give":{"apple":1},"want":{}}`))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("create with failing name lookup = %d, want 500", w.Code)
	}
	w = httptest.NewRecorder()
	h.ListActiveTradeOffers(w, as(alice, ""))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("list with failing name lookup = %d, want 500", w.Code)
	}
}
