package pets

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
)

// t0 — фіксований момент «народження» улюбленця в тестах.
var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func newTestPet(t *testing.T) *Pet {
	t.Helper()
	p, err := NewPet("pet-1", "owner-1", "Bublyk", "cat", brain.GenerateTraits(42), t0)
	if err != nil {
		t.Fatalf("NewPet: %v", err)
	}
	return p
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func assertStats(t *testing.T, got, want Stats) {
	t.Helper()
	if !approx(got.Satiety, want.Satiety) || !approx(got.Mood, want.Mood) ||
		!approx(got.Energy, want.Energy) || !approx(got.Cleanliness, want.Cleanliness) {
		t.Fatalf("stats = %+v, want %+v", got, want)
	}
}

func TestNewPet_Validation(t *testing.T) {
	tests := []struct {
		name, petName, appearance string
		wantErr                   bool
		wantName                  string
	}{
		{name: "valid", petName: "Bublyk", appearance: "cat", wantName: "Bublyk"},
		{name: "name is trimmed", petName: "  Bo  ", appearance: "cat", wantName: "Bo"},
		{name: "cyrillic 20 runes", petName: strings.Repeat("ж", 20), appearance: "cat", wantName: strings.Repeat("ж", 20)},
		{name: "appearance with dash, underscore, digits", petName: "Bo", appearance: "cat-1_A", wantName: "Bo"},
		{name: "name too short", petName: "B", appearance: "cat", wantErr: true},
		{name: "name too short after trim", petName: "  B  ", appearance: "cat", wantErr: true},
		{name: "name too long", petName: strings.Repeat("a", 21), appearance: "cat", wantErr: true},
		{name: "control character", petName: "Bo\x00b", appearance: "cat", wantErr: true},
		{name: "zero-width character", petName: "Bo​b", appearance: "cat", wantErr: true},
		{name: "invalid utf-8", petName: "Bo\xffb", appearance: "cat", wantErr: true},
		{name: "empty appearance", petName: "Bo", appearance: "", wantErr: true},
		{name: "appearance too long", petName: "Bo", appearance: strings.Repeat("a", 33), wantErr: true},
		{name: "non-latin appearance", petName: "Bo", appearance: "кіт", wantErr: true},
		{name: "appearance with space", petName: "Bo", appearance: "big cat", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPet("id", "owner", tt.petName, tt.appearance, nil, t0)
			if tt.wantErr {
				if !errors.Is(err, apperr.ErrInvalid) {
					t.Fatalf("err = %v, want ErrInvalid", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if p.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", p.Name, tt.wantName)
			}
		})
	}
}

func TestNewPet_InitialState(t *testing.T) {
	p := newTestPet(t)
	assertStats(t, p.Stats, InitialStats)
	if !p.BornAt.Equal(t0) || !p.UpdatedAt.Equal(t0) {
		t.Errorf("BornAt/UpdatedAt = %v/%v, want %v", p.BornAt, p.UpdatedAt, t0)
	}
	if p.LastActions == nil || len(p.LastActions) != 0 {
		t.Errorf("LastActions = %v, want empty non-nil map", p.LastActions)
	}
}

func TestRecompute_LazyDecay(t *testing.T) {
	tests := []struct {
		name    string
		elapsed time.Duration
		want    Stats
	}{
		{"one hour", time.Hour, Stats{Satiety: 74, Mood: 76, Energy: 77, Cleanliness: 78}},
		{"fractional hours", 90 * time.Minute, Stats{Satiety: 71, Mood: 74, Energy: 75.5, Cleanliness: 77}},
		{"ten hours", 10 * time.Hour, Stats{Satiety: 20, Mood: 40, Energy: 50, Cleanliness: 60}},
		{"clamped at zero", 100 * time.Hour, Stats{Satiety: 0, Mood: 0, Energy: 0, Cleanliness: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestPet(t)
			now := t0.Add(tt.elapsed)
			p.Recompute(now)
			assertStats(t, p.Stats, tt.want)
			if !p.UpdatedAt.Equal(now) {
				t.Errorf("UpdatedAt = %v, want %v", p.UpdatedAt, now)
			}
		})
	}
}

func TestRecompute_IsIncremental(t *testing.T) {
	// Два перерахунки по 30 хв дають той самий результат, що й один на годину.
	a, b := newTestPet(t), newTestPet(t)
	a.Recompute(t0.Add(30 * time.Minute))
	a.Recompute(t0.Add(time.Hour))
	b.Recompute(t0.Add(time.Hour))
	assertStats(t, a.Stats, b.Stats)
}

func TestRecompute_IgnoresPastAndPresent(t *testing.T) {
	for _, now := range []time.Time{t0, t0.Add(-time.Hour)} {
		p := newTestPet(t)
		p.Recompute(now)
		assertStats(t, p.Stats, InitialStats)
		if !p.UpdatedAt.Equal(t0) {
			t.Errorf("Recompute(%v) moved UpdatedAt to %v", now, p.UpdatedAt)
		}
	}
}

func TestApply_EffectAndClamp(t *testing.T) {
	rules := DefaultRules()
	tests := []struct {
		action Action
		want   Stats
	}{
		// Ситість 80+30 обрізається до 100.
		{ActionFeed, Stats{Satiety: 100, Mood: 85, Energy: 80, Cleanliness: 80}},
		{ActionPlay, Stats{Satiety: 75, Mood: 100, Energy: 70, Cleanliness: 75}},
		{ActionSleep, Stats{Satiety: 75, Mood: 80, Energy: 100, Cleanliness: 80}},
		{ActionWash, Stats{Satiety: 80, Mood: 75, Energy: 80, Cleanliness: 100}},
	}
	for _, tt := range tests {
		t.Run(string(tt.action), func(t *testing.T) {
			p := newTestPet(t)
			now := t0.Add(time.Second)
			if err := p.Apply(rules[tt.action], now); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			assertStats(t, p.Stats, tt.want)
			if got := p.LastActions[tt.action]; !got.Equal(now) {
				t.Errorf("LastActions[%s] = %v, want %v", tt.action, got, now)
			}
			if !p.UpdatedAt.Equal(now) {
				t.Errorf("UpdatedAt = %v, want %v", p.UpdatedAt, now)
			}
		})
	}
}

func TestApply_ClampsAtZero(t *testing.T) {
	p := newTestPet(t)
	p.Stats = Stats{Satiety: 2, Mood: 50, Energy: 5, Cleanliness: 3}
	if err := p.Apply(DefaultRules()[ActionPlay], t0); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	assertStats(t, p.Stats, Stats{Satiety: 0, Mood: 75, Energy: 0, Cleanliness: 0})
}

func TestApply_DriftsTraits(t *testing.T) {
	p := newTestPet(t)
	before := p.Traits.Weight(brain.TraitPlayful)
	if err := p.Apply(DefaultRules()[ActionPlay], t0); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if after := p.Traits.Weight(brain.TraitPlayful); after <= before && before < 1 {
		t.Errorf("playful = %v after play, want > %v", after, before)
	}
}

func TestCooldown(t *testing.T) {
	rules := DefaultRules()
	feed := rules[ActionFeed] // кулдаун 5 хв
	p := newTestPet(t)

	if left := p.CooldownLeft(feed, t0); left != 0 {
		t.Fatalf("CooldownLeft before any action = %v, want 0", left)
	}
	if err := p.Apply(feed, t0); err != nil {
		t.Fatalf("first feed: %v", err)
	}
	snapshot := p.Clone()

	// Через 2 хв годувати ще рано.
	err := p.Apply(feed, t0.Add(2*time.Minute))
	var cd *CooldownError
	if !errors.As(err, &cd) {
		t.Fatalf("second feed err = %v, want *CooldownError", err)
	}
	if !errors.Is(err, apperr.ErrTooEarly) {
		t.Errorf("CooldownError must unwrap to ErrTooEarly")
	}
	if cd.Action != ActionFeed || cd.Left != 3*time.Minute || cd.RetryAfter() != 3*time.Minute {
		t.Errorf("CooldownError = %+v, want feed with 3m left", cd)
	}
	if !strings.Contains(cd.Error(), "3m0s") {
		t.Errorf("Error() = %q, want remaining time", cd.Error())
	}
	// Відхилена дія не змінює стан.
	assertStats(t, p.Stats, snapshot.Stats)
	if !p.LastActions[ActionFeed].Equal(t0) {
		t.Errorf("rejected action changed LastActions")
	}

	// Кулдаун однієї дії не блокує іншу.
	if err := p.Apply(rules[ActionPlay], t0.Add(2*time.Minute)); err != nil {
		t.Errorf("play during feed cooldown: %v", err)
	}

	// Рівно через 5 хв дія знову доступна.
	if left := p.CooldownLeft(feed, t0.Add(5*time.Minute)); left != 0 {
		t.Errorf("CooldownLeft at boundary = %v, want 0", left)
	}
	if err := p.Apply(feed, t0.Add(5*time.Minute)); err != nil {
		t.Errorf("feed after cooldown: %v", err)
	}
}

func TestTimeToThreshold(t *testing.T) {
	p := newTestPet(t)
	// Ситість 80 падає на 6/год: до 20 рівно 10 год, і це найшвидший показник.
	d, stat, ok := p.TimeToThreshold(LowStatThreshold)
	if !ok || stat != StatSatiety || d != 10*time.Hour {
		t.Fatalf("TimeToThreshold = %v, %s, %v; want 10h, satiety, true", d, stat, ok)
	}

	p.Stats = Stats{Satiety: 10, Mood: 10, Energy: 10, Cleanliness: 10}
	if _, _, ok := p.TimeToThreshold(LowStatThreshold); ok {
		t.Errorf("all stats already below threshold: want ok = false")
	}

	p.Stats = Stats{Satiety: 5, Mood: 30, Energy: 90, Cleanliness: 90}
	d, stat, ok = p.TimeToThreshold(LowStatThreshold)
	if !ok || stat != StatMood || d != 150*time.Minute {
		t.Errorf("TimeToThreshold = %v, %s, %v; want 2h30m, mood, true", d, stat, ok)
	}
}

func TestLowStats_SortedByValue(t *testing.T) {
	p := newTestPet(t)
	if got := p.LowStats(LowStatThreshold); len(got) != 0 {
		t.Fatalf("LowStats for a fresh pet = %v, want none", got)
	}
	p.Stats = Stats{Satiety: 15, Mood: 50, Energy: 3, Cleanliness: 19.9}
	got := p.LowStats(LowStatThreshold)
	want := []StatName{StatEnergy, StatSatiety, StatCleanliness}
	if strings.Join(statStrings(got), ",") != strings.Join(statStrings(want), ",") {
		t.Errorf("LowStats = %v, want %v", got, want)
	}
}

func statStrings(s []StatName) []string {
	out := make([]string, len(s))
	for i, n := range s {
		out[i] = string(n)
	}
	return out
}

func TestStats_Get(t *testing.T) {
	s := Stats{Satiety: 1, Mood: 2, Energy: 3, Cleanliness: 4}
	for i, n := range StatNames {
		if got := s.Get(n); got != float64(i+1) {
			t.Errorf("Get(%s) = %v, want %v", n, got, i+1)
		}
	}
	if got := s.Get("unknown"); got != 0 {
		t.Errorf("Get(unknown) = %v, want 0", got)
	}
}

func TestStageAt(t *testing.T) {
	tests := []struct {
		age  time.Duration
		want Stage
	}{
		{0, StageEgg},
		{10*time.Minute - time.Second, StageEgg},
		{10 * time.Minute, StageBaby},
		{24*time.Hour - time.Second, StageBaby},
		{24 * time.Hour, StageChild},
		{3 * 24 * time.Hour, StageTeen},
		{7*24*time.Hour - time.Second, StageTeen},
		{7 * 24 * time.Hour, StageAdult},
		{365 * 24 * time.Hour, StageAdult},
	}
	p := newTestPet(t)
	for _, tt := range tests {
		if got := p.Stage(t0.Add(tt.age)); got != tt.want {
			t.Errorf("Stage at age %v = %s, want %s", tt.age, got, tt.want)
		}
	}
}

func TestClone_IsDeep(t *testing.T) {
	p := newTestPet(t)
	p.LastActions[ActionFeed] = t0
	c := p.Clone()
	c.LastActions[ActionPlay] = t0
	c.Traits[brain.TraitShy] = 0.99
	c.Stats.Mood = 1
	if _, ok := p.LastActions[ActionPlay]; ok {
		t.Error("changing clone's LastActions changed the original")
	}
	if p.Traits[brain.TraitShy] == 0.99 {
		t.Error("changing clone's Traits changed the original")
	}
	if p.Stats.Mood == 1 {
		t.Error("changing clone's Stats changed the original")
	}
}

func TestBrainInput_IsStablePerPet(t *testing.T) {
	a, b := newTestPet(t), newTestPet(t)
	if a.BrainInput().Seed != b.BrainInput().Seed {
		t.Error("same pet ID must give the same brain seed")
	}
	b.ID = "pet-2"
	if a.BrainInput().Seed == b.BrainInput().Seed {
		t.Error("different pet IDs should give different brain seeds")
	}
}
