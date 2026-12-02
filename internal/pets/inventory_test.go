package pets

import (
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
)

func newInv(items map[string]int) *Inventory {
	inv := NewInventory("owner-1")
	inv.Put(items)
	return inv
}

func assertItems(t *testing.T, inv *Inventory, want map[string]int) {
	t.Helper()
	if got := inv.Counts(); !maps.Equal(got, want) {
		t.Fatalf("items = %v, want %v", got, want)
	}
}

func TestInventory_AddPutCounts(t *testing.T) {
	inv := NewInventory("owner-1")
	inv.Add("apple", 2)
	inv.Put(map[string]int{"apple": 1, "fish": 3})
	inv.Items["soap"] = 0 // нульові позиції не показуються
	assertItems(t, inv, map[string]int{"apple": 3, "fish": 3})
}

func TestCatalog_Validate(t *testing.T) {
	c := DefaultCatalog()
	tests := []struct {
		name    string
		items   map[string]int
		wantErr bool
	}{
		{"empty", map[string]int{}, false},
		{"known items", map[string]int{"apple": 2, "soap": 1}, false},
		{"unknown item", map[string]int{"sword": 1}, true},
		{"zero quantity", map[string]int{"apple": 0}, true},
		{"negative quantity", map[string]int{"apple": -1}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := c.Validate(tt.items)
			if tt.wantErr != (err != nil) {
				t.Fatalf("Validate(%v) = %v, wantErr %v", tt.items, err, tt.wantErr)
			}
			if err != nil && (!errors.Is(err, ErrBadItems) || !errors.Is(err, apperr.ErrInvalid)) {
				t.Errorf("err = %v, want ErrBadItems (ErrInvalid)", err)
			}
		})
	}
}

func TestInventory_Take(t *testing.T) {
	inv := newInv(map[string]int{"apple": 3, "fish": 1})
	if err := inv.Take(map[string]int{"apple": 2, "fish": 1}); err != nil {
		t.Fatalf("Take: %v", err)
	}
	assertItems(t, inv, map[string]int{"apple": 1})
}

func TestInventory_Take_IsAllOrNothing(t *testing.T) {
	inv := newInv(map[string]int{"apple": 3, "fish": 1})
	// Яблук вистачає, риби ні: не має списатися нічого.
	err := inv.Take(map[string]int{"apple": 2, "fish": 2})
	if !errors.Is(err, ErrNoItem) || !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("err = %v, want ErrNoItem (ErrConflict)", err)
	}
	assertItems(t, inv, map[string]int{"apple": 3, "fish": 1})

	if err := inv.Take(map[string]int{"ball": 1}); !errors.Is(err, ErrNoItem) {
		t.Errorf("taking a missing item: err = %v, want ErrNoItem", err)
	}
}

func TestInventory_ConsumeKind(t *testing.T) {
	c := DefaultCatalog()
	inv := newInv(map[string]int{"apple": 1, "fish": 1, "soap": 1})

	// Предмети одного типу витрачаються в алфавітному порядку: спочатку apple, потім fish.
	for _, want := range []string{"apple", "fish"} {
		item, err := inv.ConsumeKind(ItemFood, c)
		if err != nil {
			t.Fatalf("ConsumeKind(food): %v", err)
		}
		if item.ID != want || item.Kind != ItemFood {
			t.Fatalf("consumed %+v, want %s", item, want)
		}
	}
	if _, err := inv.ConsumeKind(ItemFood, c); !errors.Is(err, ErrNoItem) {
		t.Fatalf("no food left: err = %v, want ErrNoItem", err)
	}
	assertItems(t, inv, map[string]int{"soap": 1})
}

func TestInventory_ConsumeKind_SkipsUnknownAndEmpty(t *testing.T) {
	inv := newInv(map[string]int{"fish": 1})
	inv.Items["apple"] = 0   // закінчився
	inv.Items["mystery"] = 5 // немає в каталозі
	item, err := inv.ConsumeKind(ItemFood, DefaultCatalog())
	if err != nil || item.ID != "fish" {
		t.Fatalf("ConsumeKind = %+v, %v; want fish", item, err)
	}
}

func TestInventory_Clone_IsDeep(t *testing.T) {
	inv := newInv(map[string]int{"apple": 1})
	c := inv.Clone()
	c.Add("apple", 5)
	assertItems(t, inv, map[string]int{"apple": 1})
}

func TestInventory_DailyReward(t *testing.T) {
	reward := map[string]int{"apple": 3}
	inv := NewInventory("owner-1")

	// Першу нагороду можна взяти одразу.
	day1 := time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC)
	if left := inv.DailyRewardIn(day1); left != 0 {
		t.Fatalf("DailyRewardIn before first claim = %v, want 0", left)
	}
	if err := inv.ClaimDaily(reward, day1); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	assertItems(t, inv, map[string]int{"apple": 3})

	// Того ж дня — ні; чекати до опівночі UTC, а не 24 години.
	later := day1.Add(30 * time.Minute)
	err := inv.ClaimDaily(reward, later)
	var tooEarly *RewardTooEarlyError
	if !errors.As(err, &tooEarly) || !errors.Is(err, apperr.ErrTooEarly) {
		t.Fatalf("second claim err = %v, want RewardTooEarlyError", err)
	}
	if tooEarly.Left != 30*time.Minute || tooEarly.RetryAfter() != 30*time.Minute {
		t.Errorf("Left = %v, want 30m until midnight", tooEarly.Left)
	}
	if tooEarly.Error() == "" {
		t.Error("Error() is empty")
	}
	assertItems(t, inv, map[string]int{"apple": 3})

	// Опівночі наступного дня — знову можна.
	midnight := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	if err := inv.ClaimDaily(reward, midnight); err != nil {
		t.Fatalf("claim next day: %v", err)
	}
	assertItems(t, inv, map[string]int{"apple": 6})
}

func TestInventory_DailyReward_UsesUTCDay(t *testing.T) {
	kyiv := time.FixedZone("UTC+2", 2*60*60)
	inv := NewInventory("owner-1")
	// 01:00 за Києвом — це ще 23:00 попереднього дня за UTC.
	claimed := time.Date(2026, 1, 2, 1, 0, 0, 0, kyiv)
	if err := inv.ClaimDaily(map[string]int{"apple": 1}, claimed); err != nil {
		t.Fatal(err)
	}
	if left := inv.DailyRewardIn(claimed); left != time.Hour {
		t.Errorf("DailyRewardIn = %v, want 1h until UTC midnight", left)
	}
}
