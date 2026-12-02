package pets

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/api/oapi"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

// call викликає метод хендлера від імені власника фікстури, як це робить
// згенерований роутер після middleware автентифікації.
func (f *fixture) call(t *testing.T, h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r = r.WithContext(httpx.WithUserID(r.Context(), f.owner))
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func decodeJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return v
}

func TestHandler_CreateAndGetPet(t *testing.T) {
	f := newFixture(t)
	h := NewHandler(f.svc, f.clk)

	w := f.call(t, h.GetMyPet, "")
	if w.Code != http.StatusNotFound || decodeJSON[oapi.Error](t, w).Error != "not_found" {
		t.Fatalf("GetMyPet before create = %d %s, want 404 not_found", w.Code, w.Body)
	}

	w = f.call(t, h.CreatePet, `{"name":"Bublyk","appearance":"cat"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("CreatePet = %d %s, want 201", w.Code, w.Body)
	}
	created := decodeJSON[oapi.Pet](t, w)
	if created.Name != "Bublyk" || created.Stage != oapi.Stage(StageEgg) || created.Stats.Satiety != 80 {
		t.Errorf("created pet = %+v", created)
	}
	if len(created.Cooldowns) != 4 || created.Cooldowns["feed"] != 0 {
		t.Errorf("cooldowns = %v, want 4 actions available", created.Cooldowns)
	}

	// Показники округлюються до цілих у відповіді API.
	f.clk.Advance(90 * time.Minute)
	w = f.call(t, h.GetMyPet, "")
	got := decodeJSON[oapi.Pet](t, w)
	if w.Code != http.StatusOK || got.Stats.Satiety != 71 || got.Stats.Energy != 76 || got.Stage != oapi.Stage(StageBaby) {
		t.Errorf("GetMyPet = %d %+v, want satiety 71, energy 76 (75.5 rounded), stage baby", w.Code, got)
	}
}

func TestHandler_CreatePet_Errors(t *testing.T) {
	f := newFixture(t)
	h := NewHandler(f.svc, f.clk)
	tests := []struct {
		name, body string
		wantStatus int
		wantCode   string
	}{
		{"malformed JSON", `{"name":`, http.StatusBadRequest, "invalid"},
		{"unknown field", `{"name":"Bo","appearance":"cat","admin":true}`, http.StatusBadRequest, "invalid"},
		{"short name", `{"name":"B","appearance":"cat"}`, http.StatusBadRequest, "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := f.call(t, h.CreatePet, tt.body)
			if w.Code != tt.wantStatus || decodeJSON[oapi.Error](t, w).Error != tt.wantCode {
				t.Errorf("got %d %s, want %d %s", w.Code, w.Body, tt.wantStatus, tt.wantCode)
			}
		})
	}

	f.call(t, h.CreatePet, `{"name":"Bublyk","appearance":"cat"}`)
	if w := f.call(t, h.CreatePet, `{"name":"Again","appearance":"cat"}`); w.Code != http.StatusConflict {
		t.Errorf("second pet = %d, want 409", w.Code)
	}
}

func TestHandler_PerformAction(t *testing.T) {
	f := newFixture(t)
	h := NewHandler(f.svc, f.clk)
	f.createPet(t)

	w := f.call(t, h.PerformAction, `{"action":"feed"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("feed = %d %s, want 200", w.Code, w.Body)
	}
	res := decodeJSON[oapi.ActionResult](t, w)
	if res.Points != 10 || res.UsedItem == nil || res.UsedItem.Id != "apple" || res.Reaction.Event != "feed" {
		t.Errorf("feed result = %+v", res)
	}
	if res.Pet.Cooldowns["feed"] != 300 {
		t.Errorf("feed cooldown = %d s, want 300", res.Pet.Cooldowns["feed"])
	}

	// Повтор під час кулдауну: 429 з Retry-After у секундах (FR-PET-05).
	f.clk.Advance(90 * time.Second)
	w = f.call(t, h.PerformAction, `{"action":"feed"}`)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "210" {
		t.Errorf("repeat feed = %d, Retry-After %q; want 429, 210", w.Code, w.Header().Get("Retry-After"))
	}
	if decodeJSON[oapi.Error](t, w).Error != "cooldown" {
		t.Errorf("error code = %s, want cooldown", w.Body)
	}

	// Play не витрачає предметів: usedItem відсутній.
	w = f.call(t, h.PerformAction, `{"action":"play"}`)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "usedItem") {
		t.Errorf("play = %d %s, want 200 without usedItem", w.Code, w.Body)
	}

	if w := f.call(t, h.PerformAction, `{"action":"dance"}`); w.Code != http.StatusBadRequest {
		t.Errorf("unknown action = %d, want 400", w.Code)
	}
	if w := f.call(t, h.PerformAction, `not json`); w.Code != http.StatusBadRequest {
		t.Errorf("malformed body = %d, want 400", w.Code)
	}
}

func TestHandler_PerformAction_NoItem(t *testing.T) {
	f := newFixture(t)
	h := NewHandler(f.svc, f.clk)
	f.createPet(t)
	_ = f.svc.ReserveItems(f.ctx, f.owner, map[string]int{"soap": StarterItems["soap"]})

	w := f.call(t, h.PerformAction, `{"action":"wash"}`)
	if w.Code != http.StatusConflict || decodeJSON[oapi.Error](t, w).Error != "conflict" {
		t.Errorf("wash without soap = %d %s, want 409 conflict", w.Code, w.Body)
	}
}

func TestHandler_PerformAction_NoPet(t *testing.T) {
	f := newFixture(t)
	h := NewHandler(f.svc, f.clk)
	if w := f.call(t, h.PerformAction, `{"action":"feed"}`); w.Code != http.StatusNotFound {
		t.Errorf("action without a pet = %d, want 404", w.Code)
	}
}

func TestHandler_InventoryAndDailyReward(t *testing.T) {
	f := newFixture(t)
	h := NewHandler(f.svc, f.clk)
	f.createPet(t)

	inv := decodeJSON[oapi.Inventory](t, f.call(t, h.GetInventory, ""))
	if inv.Items["apple"] != StarterItems["apple"] || inv.DailyRewardIn != 0 {
		t.Errorf("inventory = %+v, want starter items and reward available", inv)
	}

	w := f.call(t, h.ClaimDailyReward, "")
	if w.Code != http.StatusOK {
		t.Fatalf("ClaimDailyReward = %d %s", w.Code, w.Body)
	}
	reward := decodeJSON[oapi.DailyReward](t, w)
	if reward.Granted["apple"] != DailyRewardItems["apple"] {
		t.Errorf("granted = %v", reward.Granted)
	}
	// t0 — 12:00 UTC, тож наступна нагорода опівночі, через 12 год.
	if reward.Inventory.DailyRewardIn != 12*60*60 {
		t.Errorf("dailyRewardIn = %d, want %d", reward.Inventory.DailyRewardIn, 12*60*60)
	}

	w = f.call(t, h.ClaimDailyReward, "")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "43200" {
		t.Errorf("second claim = %d, Retry-After %q; want 429, 43200", w.Code, w.Header().Get("Retry-After"))
	}
}
