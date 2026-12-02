package pets

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/tx"
)

// spy записує побічні ефекти, які сервіс запускає після COMMIT.
type spy struct {
	mu        sync.Mutex
	points    map[string]int
	published []*Pet
	lowStat   []time.Time
	replicas  []brain.Reaction
}

func (s *spy) AddPoints(_ context.Context, ownerID string, points int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.points == nil {
		s.points = map[string]int{}
	}
	s.points[ownerID] += points
	return nil
}

func (s *spy) PetUpdated(_ context.Context, p *Pet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.published = append(s.published, p)
}

func (s *spy) ScheduleLowStatCheck(_ context.Context, _ string, _, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lowStat = append(s.lowStat, at)
	return nil
}

func (s *spy) RequestReplica(_ context.Context, _ *Pet, r brain.Reaction) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replicas = append(s.replicas, r)
}

type fixture struct {
	svc   *Service
	clk   *clock.Manual
	pets  *MemoryPetRepository
	inv   *MemoryInventoryRepository
	spy   *spy
	ctx   context.Context
	owner string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		clk:   clock.NewManual(t0),
		pets:  NewMemoryPetRepository(),
		inv:   NewMemoryInventoryRepository(),
		spy:   &spy{},
		ctx:   context.Background(),
		owner: "owner-1",
	}
	f.svc = NewService(Deps{
		Pets:      f.pets,
		Inventory: f.inv,
		Tx:        &tx.Local{},
		Brain:     brain.NewUtilityBrain(42),
		Clock:     f.clk,
		LowStat:   f.spy,
		Publisher: f.spy,
		Scorer:    f.spy,
		Replicas:  f.spy,
	})
	return f
}

func (f *fixture) createPet(t *testing.T) *Pet {
	t.Helper()
	p, err := f.svc.Create(f.ctx, f.owner, "Bublyk", "cat")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return p
}

func (f *fixture) items(t *testing.T, owner string) map[string]int {
	t.Helper()
	inv, err := f.svc.Inventory(f.ctx, owner)
	if err != nil {
		t.Fatalf("Inventory: %v", err)
	}
	return inv.Counts()
}

func TestService_DefaultsAreFilled(t *testing.T) {
	svc := NewService(Deps{})
	if len(svc.Rules()) != 4 {
		t.Errorf("Rules() = %d rules, want 4 default rules", len(svc.Rules()))
	}
	if len(svc.d.Catalog) == 0 || len(svc.d.DailyReward) == 0 {
		t.Error("catalog and daily reward must default to built-in values")
	}
}

func TestService_Create(t *testing.T) {
	f := newFixture(t)
	p := f.createPet(t)

	if p.OwnerID != f.owner || p.ID == "" || len(p.Traits) != len(brain.AllTraits) {
		t.Fatalf("created pet = %+v", p)
	}
	assertStats(t, p.Stats, InitialStats)
	// Новий гравець отримує стартовий набір предметів.
	if got := f.items(t, f.owner); !maps.Equal(got, StarterItems) {
		t.Errorf("starter inventory = %v, want %v", got, StarterItems)
	}
	// Після COMMIT улюбленця опубліковано й заплановано перевірку низьких показників (через 10 год).
	if len(f.spy.published) != 1 {
		t.Errorf("published %d updates, want 1", len(f.spy.published))
	}
	if len(f.spy.lowStat) != 1 || !f.spy.lowStat[0].Equal(t0.Add(10*time.Hour)) {
		t.Errorf("low stat check at %v, want %v", f.spy.lowStat, t0.Add(10*time.Hour))
	}
}

func TestService_Create_SecondPetIsRejected(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	_, err := f.svc.Create(f.ctx, f.owner, "Second", "dog")
	if !errors.Is(err, ErrPetExists) || !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("err = %v, want ErrPetExists (ErrConflict)", err)
	}
	if len(f.spy.published) != 1 {
		t.Errorf("failed create must not publish anything")
	}
}

func TestService_Create_InvalidInput(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Create(f.ctx, f.owner, "B", "cat"); !errors.Is(err, apperr.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	if _, err := f.pets.ByOwner(f.ctx, f.owner); !errors.Is(err, ErrPetNotFound) {
		t.Errorf("invalid input must not store a pet")
	}
}

func TestService_Get_RecomputesLazily(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	f.clk.Advance(2 * time.Hour)

	p, err := f.svc.Get(f.ctx, f.owner)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	assertStats(t, p.Stats, Stats{Satiety: 68, Mood: 72, Energy: 74, Cleanliness: 76})

	// Читання не зберігає перерахований стан: у сховищі він обчислюється лише під час дії.
	stored, _ := f.pets.ByOwner(f.ctx, f.owner)
	if !stored.UpdatedAt.Equal(t0) {
		t.Errorf("Get must not write; stored UpdatedAt = %v", stored.UpdatedAt)
	}
}

func TestService_Get_NotFound(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Get(f.ctx, "nobody"); !errors.Is(err, ErrPetNotFound) || !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("err = %v, want ErrPetNotFound", err)
	}
}

func TestService_Perform_Feed(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	f.clk.Advance(time.Hour)

	res, err := f.svc.Perform(f.ctx, f.owner, ActionFeed)
	if err != nil {
		t.Fatalf("Perform: %v", err)
	}
	// Спочатку ліниво перераховано годину розпаду (80-6=74), потім застосовано +30 і обрізано до 100.
	assertStats(t, res.Pet.Stats, Stats{Satiety: 100, Mood: 81, Energy: 77, Cleanliness: 78})
	if res.Points != 10 {
		t.Errorf("Points = %d, want 10", res.Points)
	}
	if res.Used == nil || res.Used.ID != "apple" {
		t.Errorf("Used = %+v, want apple", res.Used)
	}
	if res.Reaction.Event != brain.EventFeed || res.Reaction.Emotion == "" {
		t.Errorf("Reaction = %+v, want a reaction to feed", res.Reaction)
	}

	// Предмет списано, стан збережено, очки й побічні ефекти — після COMMIT.
	if got := f.items(t, f.owner)["apple"]; got != StarterItems["apple"]-1 {
		t.Errorf("apples = %d, want %d", got, StarterItems["apple"]-1)
	}
	stored, _ := f.pets.ByOwner(f.ctx, f.owner)
	if !stored.LastActions[ActionFeed].Equal(f.clk.Now()) {
		t.Error("action time was not saved")
	}
	if f.spy.points[f.owner] != 10 {
		t.Errorf("scorer got %d points, want 10", f.spy.points[f.owner])
	}
	if len(f.spy.replicas) != 1 || len(f.spy.published) != 2 {
		t.Errorf("replicas = %d, published = %d; want 1 and 2", len(f.spy.replicas), len(f.spy.published))
	}
}

func TestService_Perform_WithoutItem(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	// Play не потребує предмета.
	res, err := f.svc.Perform(f.ctx, f.owner, ActionPlay)
	if err != nil {
		t.Fatalf("Perform(play): %v", err)
	}
	if res.Used != nil {
		t.Errorf("play used %+v, want no item", res.Used)
	}
	if got := f.items(t, f.owner); !maps.Equal(got, StarterItems) {
		t.Errorf("inventory changed to %v", got)
	}
}

func TestService_Perform_Cooldown(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	if _, err := f.svc.Perform(f.ctx, f.owner, ActionFeed); err != nil {
		t.Fatal(err)
	}
	f.clk.Advance(time.Minute)
	pointsBefore, itemsBefore := f.spy.points[f.owner], f.items(t, f.owner)

	_, err := f.svc.Perform(f.ctx, f.owner, ActionFeed)
	var cd *CooldownError
	if !errors.As(err, &cd) || cd.Left != 4*time.Minute {
		t.Fatalf("err = %v, want cooldown with 4m left", err)
	}
	// Відхилена дія не списує предмет і не нараховує очок.
	if got := f.items(t, f.owner); !maps.Equal(got, itemsBefore) {
		t.Errorf("inventory changed on rejected action: %v -> %v", itemsBefore, got)
	}
	if f.spy.points[f.owner] != pointsBefore {
		t.Error("points awarded for rejected action")
	}

	f.clk.Advance(4 * time.Minute)
	if _, err := f.svc.Perform(f.ctx, f.owner, ActionFeed); err != nil {
		t.Errorf("feed after cooldown: %v", err)
	}
}

func TestService_Perform_NoItemInInventory(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	inv, _ := f.inv.Get(f.ctx, f.owner)
	delete(inv.Items, "soap")
	_ = f.inv.Save(f.ctx, inv)

	_, err := f.svc.Perform(f.ctx, f.owner, ActionWash)
	if !errors.Is(err, ErrNoItem) || !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("err = %v, want ErrNoItem (ErrConflict)", err)
	}
	stored, _ := f.pets.ByOwner(f.ctx, f.owner)
	if _, ok := stored.LastActions[ActionWash]; ok {
		t.Error("failed wash must not start a cooldown")
	}
	if f.spy.points[f.owner] != 0 {
		t.Error("failed wash must not award points")
	}
}

func TestService_Perform_UnknownActionAndMissingPet(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Perform(f.ctx, f.owner, "dance"); !errors.Is(err, ErrUnknownAction) || !errors.Is(err, apperr.ErrInvalid) {
		t.Errorf("unknown action: err = %v, want ErrUnknownAction", err)
	}
	if _, err := f.svc.Perform(f.ctx, f.owner, ActionPlay); !errors.Is(err, ErrPetNotFound) {
		t.Errorf("no pet: err = %v, want ErrPetNotFound", err)
	}
}

func TestService_Perform_WorksWithoutOptionalPorts(t *testing.T) {
	// Без рейтингу, реплік, публікації й push гра все одно працює (NFR-REL-03).
	clk := clock.NewManual(t0)
	svc := NewService(Deps{
		Pets: NewMemoryPetRepository(), Inventory: NewMemoryInventoryRepository(),
		Tx: &tx.Local{}, Brain: brain.NewUtilityBrain(1), Clock: clk,
	})
	ctx := context.Background()
	if _, err := svc.Create(ctx, "o", "Bublyk", "cat"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Perform(ctx, "o", ActionFeed); err != nil {
		t.Fatalf("Perform without optional ports: %v", err)
	}
}

func TestService_Desire(t *testing.T) {
	f := newFixture(t)
	p := f.createPet(t)
	p.Stats = Stats{Satiety: 1, Mood: 100, Energy: 100, Cleanliness: 100}
	if got := f.svc.Desire(p); got != brain.BehaviorEat {
		t.Errorf("starving pet desire = %s, want %s", got, brain.BehaviorEat)
	}
}

func TestService_ClaimDailyReward(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)

	reward, inv, err := f.svc.ClaimDailyReward(f.ctx, f.owner)
	if err != nil {
		t.Fatalf("ClaimDailyReward: %v", err)
	}
	if !maps.Equal(reward, DailyRewardItems) {
		t.Errorf("reward = %v, want %v", reward, DailyRewardItems)
	}
	if inv.Counts()["apple"] != StarterItems["apple"]+DailyRewardItems["apple"] {
		t.Errorf("apples after reward = %d", inv.Counts()["apple"])
	}
	// Змінювати повернуту мапу безпечно: це копія.
	reward["apple"] = 999
	if DailyRewardItems["apple"] == 999 {
		t.Fatal("returned reward aliases the package default")
	}

	if _, _, err := f.svc.ClaimDailyReward(f.ctx, f.owner); !errors.Is(err, apperr.ErrTooEarly) {
		t.Errorf("second claim err = %v, want ErrTooEarly", err)
	}
	f.clk.Advance(24 * time.Hour)
	if _, _, err := f.svc.ClaimDailyReward(f.ctx, f.owner); err != nil {
		t.Errorf("claim next day: %v", err)
	}
}

func TestService_CheckItems_DoesNotChangeInventory(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	if err := f.svc.CheckItems(f.ctx, f.owner, map[string]int{"apple": 5}); err != nil {
		t.Fatalf("CheckItems: %v", err)
	}
	if err := f.svc.CheckItems(f.ctx, f.owner, map[string]int{"apple": 6}); !errors.Is(err, ErrNoItem) {
		t.Errorf("too many apples: err = %v, want ErrNoItem", err)
	}
	if err := f.svc.CheckItems(f.ctx, f.owner, map[string]int{"sword": 1}); !errors.Is(err, ErrBadItems) {
		t.Errorf("unknown item: err = %v, want ErrBadItems", err)
	}
	if got := f.items(t, f.owner); !maps.Equal(got, StarterItems) {
		t.Errorf("CheckItems changed inventory to %v", got)
	}
}

func TestService_ReserveAndReleaseItems(t *testing.T) {
	f := newFixture(t)
	f.createPet(t)
	items := map[string]int{"apple": 2, "ball": 1}

	if err := f.svc.ReserveItems(f.ctx, f.owner, items); err != nil {
		t.Fatalf("ReserveItems: %v", err)
	}
	got := f.items(t, f.owner)
	if got["apple"] != 3 || got["ball"] != 0 {
		t.Fatalf("after reserve = %v, want apple 3, no ball", got)
	}
	// Зарезервоване вдруге не взяти.
	if err := f.svc.ReserveItems(f.ctx, f.owner, map[string]int{"ball": 1}); !errors.Is(err, ErrNoItem) {
		t.Errorf("double reserve: err = %v, want ErrNoItem", err)
	}
	if err := f.svc.ReleaseItems(f.ctx, f.owner, items); err != nil {
		t.Fatalf("ReleaseItems: %v", err)
	}
	if got := f.items(t, f.owner); !maps.Equal(got, StarterItems) {
		t.Errorf("after release = %v, want %v", got, StarterItems)
	}

	if err := f.svc.ReserveItems(f.ctx, f.owner, map[string]int{"apple": 0}); !errors.Is(err, ErrBadItems) {
		t.Errorf("reserve zero: err = %v, want ErrBadItems", err)
	}
	if err := f.svc.ReleaseItems(f.ctx, f.owner, map[string]int{"sword": 1}); !errors.Is(err, ErrBadItems) {
		t.Errorf("release unknown: err = %v, want ErrBadItems", err)
	}
}

func TestService_ExchangeItems(t *testing.T) {
	f := newFixture(t)
	alice, bob := "alice", "bob"
	_ = f.inv.Save(f.ctx, newInvFor(alice, map[string]int{"apple": 5}))
	_ = f.inv.Save(f.ctx, newInvFor(bob, map[string]int{"fish": 2}))

	if err := f.svc.LockInventories(f.ctx, []string{alice, bob}); err != nil {
		t.Fatalf("LockInventories: %v", err)
	}
	if err := f.svc.ExchangeItems(f.ctx, alice, bob, map[string]int{"apple": 2}, map[string]int{"fish": 1}); err != nil {
		t.Fatalf("ExchangeItems: %v", err)
	}
	if got := f.items(t, alice); !maps.Equal(got, map[string]int{"apple": 3, "fish": 1}) {
		t.Errorf("alice = %v", got)
	}
	if got := f.items(t, bob); !maps.Equal(got, map[string]int{"apple": 2, "fish": 1}) {
		t.Errorf("bob = %v", got)
	}
}

func TestService_ExchangeItems_IsAtomic(t *testing.T) {
	f := newFixture(t)
	alice, bob := "alice", "bob"
	_ = f.inv.Save(f.ctx, newInvFor(alice, map[string]int{"apple": 5}))
	_ = f.inv.Save(f.ctx, newInvFor(bob, map[string]int{"fish": 2}))

	tests := []struct {
		name       string
		from, to   string
		give, want map[string]int
		wantErr    error
	}{
		{"receiver lacks items", alice, bob, map[string]int{"apple": 1}, map[string]int{"fish": 3}, ErrNoItem},
		{"sender lacks items", alice, bob, map[string]int{"apple": 6}, map[string]int{"fish": 1}, ErrNoItem},
		{"unknown item given", alice, bob, map[string]int{"sword": 1}, nil, ErrBadItems},
		{"unknown item wanted", alice, bob, nil, map[string]int{"sword": 1}, ErrBadItems},
		{"exchange with yourself", alice, alice, map[string]int{"apple": 1}, nil, ErrBadItems},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := f.svc.ExchangeItems(f.ctx, tt.from, tt.to, tt.give, tt.want)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			// Жодного предмета не переміщено.
			if got := f.items(t, alice); !maps.Equal(got, map[string]int{"apple": 5}) {
				t.Errorf("alice changed to %v", got)
			}
			if got := f.items(t, bob); !maps.Equal(got, map[string]int{"fish": 2}) {
				t.Errorf("bob changed to %v", got)
			}
		})
	}
}

func newInvFor(owner string, items map[string]int) *Inventory {
	inv := NewInventory(owner)
	inv.Put(items)
	return inv
}

func TestService_Now(t *testing.T) {
	f := newFixture(t)
	if !f.svc.Now().Equal(t0) {
		t.Errorf("Now() = %v, want clock time %v", f.svc.Now(), t0)
	}
}
