package brain

import (
	"math"
	"testing"
)

// Тести FR-AI-01 (риси характеру), FR-AI-02 (utility AI) і FR-AI-03 (відтворюваність за seed).

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// fed — ситий, бадьорий, чистий улюбленець без рис: жодна потреба не перевищує поріг бездіяльності.
func fed() Input {
	return Input{Satiety: 100, Mood: 100, Energy: 100, Cleanliness: 100, Traits: Traits{}}
}

func TestGenerateTraits(t *testing.T) {
	a := GenerateTraits(42)
	if len(a) != len(AllTraits) {
		t.Fatalf("traits = %v, want all %d traits", a, len(AllTraits))
	}
	for tr, w := range a {
		if w < 0 || w > 1 || !approx(w*100, math.Round(w*100)) {
			t.Errorf("%s = %v, want a value in 0..1 with step 0.01", tr, w)
		}
	}
	// FR-AI-03: однаковий seed — однакові риси; інший seed — інші.
	b := GenerateTraits(42)
	for _, tr := range AllTraits {
		if a[tr] != b[tr] {
			t.Fatalf("seed 42 gave %v and %v", a, b)
		}
	}
	differs := false
	for seed := uint64(1); seed < 20 && !differs; seed++ {
		c := GenerateTraits(seed)
		for _, tr := range AllTraits {
			differs = differs || c[tr] != a[tr]
		}
	}
	if !differs {
		t.Error("different seeds should give different traits")
	}
}

func TestTraits_Dominant(t *testing.T) {
	tests := []struct {
		name   string
		traits Traits
		want   Trait
	}{
		{"empty", Traits{}, ""},
		{"single max", Traits{TraitShy: 0.9, TraitLazy: 0.2, TraitPlayful: 0.5}, TraitShy},
		// За рівності перемагає перша за алфавітом, тож результат не залежить від порядку мапи.
		{"tie broken alphabetically", Traits{TraitShy: 0.7, TraitGlutton: 0.7, TraitLazy: 0.7}, TraitGlutton},
	}
	for _, tt := range tests {
		for range 20 { // мапи в Go обходяться у випадковому порядку
			if got := tt.traits.Dominant(); got != tt.want {
				t.Fatalf("%s: Dominant = %q, want %q", tt.name, got, tt.want)
			}
		}
	}
	if (Traits{TraitLazy: 0.3}).Weight(TraitShy) != 0 {
		t.Error("missing trait must weigh 0")
	}
}

func TestTraits_Drift(t *testing.T) {
	base := Traits{TraitGlutton: 0.5, TraitLazy: 0.5, TraitPlayful: 0.5, TraitShy: 0.5}
	normal := Input{Satiety: 50, Mood: 50, Energy: 50, Cleanliness: 50}
	tests := []struct {
		name   string
		ev     Event
		before Input
		want   Traits
	}{
		{"play makes playful, less lazy and shy", EventPlay, normal,
			Traits{TraitGlutton: 0.5, TraitLazy: 0.49, TraitPlayful: 0.52, TraitShy: 0.49}},
		{"sleep makes lazy", EventSleep, normal,
			Traits{TraitGlutton: 0.5, TraitLazy: 0.52, TraitPlayful: 0.49, TraitShy: 0.5}},
		{"feed when hungry", EventFeed, normal,
			Traits{TraitGlutton: 0.51, TraitLazy: 0.5, TraitPlayful: 0.5, TraitShy: 0.5}},
		{"feed when already full makes more glutton", EventFeed, Input{Satiety: 70, Mood: 50, Energy: 50, Cleanliness: 50},
			Traits{TraitGlutton: 0.52, TraitLazy: 0.5, TraitPlayful: 0.5, TraitShy: 0.5}},
		{"wash", EventWash, normal,
			Traits{TraitGlutton: 0.5, TraitLazy: 0.5, TraitPlayful: 0.5, TraitShy: 0.495}},
		{"neglected pet becomes shy", EventWash, Input{Satiety: 19, Mood: 50, Energy: 50, Cleanliness: 50},
			Traits{TraitGlutton: 0.5, TraitLazy: 0.5, TraitPlayful: 0.5, TraitShy: 0.515}},
		{"unknown event changes nothing", "dance", normal, base},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := base.Drift(tt.ev, tt.before)
			for _, tr := range AllTraits {
				if !approx(got[tr], tt.want[tr]) {
					t.Errorf("%s = %v, want %v", tr, got[tr], tt.want[tr])
				}
			}
			if base[TraitPlayful] != 0.5 {
				t.Fatal("Drift must not modify the original traits")
			}
		})
	}
}

func TestTraits_DriftIsSlowAndBounded(t *testing.T) {
	// Один догляд зсуває рису щонайбільше на 0,03 (FR-AI-01: дрейф повільний).
	tr := Traits{TraitPlayful: 0.99, TraitLazy: 0.01}
	for range 10 {
		tr = tr.Drift(EventPlay, Input{Satiety: 50, Mood: 50, Energy: 50, Cleanliness: 50})
	}
	if tr[TraitPlayful] != 1 || tr[TraitLazy] != 0 {
		t.Errorf("traits = %v, want playful clamped to 1 and lazy to 0", tr)
	}
	// Пропущені риси з'являються з вагою 0.
	empty := Traits{}.Drift(EventSleep, fed())
	if len(empty) != len(AllTraits) || !approx(empty[TraitLazy], 0.02) {
		t.Errorf("drift of empty traits = %v", empty)
	}
}

func TestConsiderations_ScoreNeeds(t *testing.T) {
	tests := []struct {
		c          Consideration
		behavior   Behavior
		needy      Input
		satisfied  Input
		boostTrait Trait
	}{
		{HungerConsideration{}, BehaviorEat, Input{Satiety: 0, Mood: 100}, Input{Satiety: 100, Mood: 100}, TraitGlutton},
		{BoredomConsideration{}, BehaviorPlay, Input{Mood: 0, Energy: 100}, Input{Mood: 100, Energy: 100}, TraitPlayful},
		{TirednessConsideration{}, BehaviorSleep, Input{Energy: 0}, Input{Energy: 100}, TraitLazy},
		{DirtConsideration{}, BehaviorWash, Input{Cleanliness: 0}, Input{Cleanliness: 100}, TraitShy},
	}
	for _, tt := range tests {
		t.Run(string(tt.behavior), func(t *testing.T) {
			if tt.c.Behavior() != tt.behavior {
				t.Fatalf("Behavior = %s, want %s", tt.c.Behavior(), tt.behavior)
			}
			needy, satisfied := tt.c.Score(tt.needy), tt.c.Score(tt.satisfied)
			if needy <= 0.5 || satisfied != 0 {
				t.Errorf("score needy = %v, satisfied = %v; want high and 0", needy, satisfied)
			}
			// Відповідна риса посилює потребу.
			boosted := tt.needy
			boosted.Traits = Traits{tt.boostTrait: 1}
			if tt.c.Score(boosted) <= needy {
				t.Errorf("trait %s must raise the score: %v <= %v", tt.boostTrait, tt.c.Score(boosted), needy)
			}
		})
	}
}

func TestConsiderations_OutOfRangeStatsAreClamped(t *testing.T) {
	h := HungerConsideration{}
	if h.Score(Input{Satiety: -50, Mood: 100}) != h.Score(Input{Satiety: 0, Mood: 100}) {
		t.Error("stat below 0 must count as 0")
	}
	if h.Score(Input{Satiety: 150, Mood: 100}) != 0 {
		t.Error("stat above 100 must count as 100")
	}
}

func TestConsiderations_Modifiers(t *testing.T) {
	// Втомленому важче хотіти гратися; сором'язливий грається менше.
	b := BoredomConsideration{}
	if b.Score(Input{Mood: 0, Energy: 0}) >= b.Score(Input{Mood: 0, Energy: 100}) {
		t.Error("low energy must lower the wish to play")
	}
	if b.Score(Input{Mood: 0, Energy: 100, Traits: Traits{TraitShy: 1}}) >= b.Score(Input{Mood: 0, Energy: 100}) {
		t.Error("shy pet must want to play less")
	}
	// Грайливий менше хоче спати.
	s := TirednessConsideration{}
	if s.Score(Input{Energy: 0, Traits: Traits{TraitPlayful: 1}}) >= s.Score(Input{Energy: 0}) {
		t.Error("playful pet must want to sleep less")
	}
	// Поганий настрій посилює голод.
	h := HungerConsideration{}
	if h.Score(Input{Satiety: 50, Mood: 0}) <= h.Score(Input{Satiety: 50, Mood: 100}) {
		t.Error("bad mood must raise hunger")
	}
}

func TestUtilityBrain_Decide(t *testing.T) {
	b := NewUtilityBrain(42)
	tests := []struct {
		name string
		in   Input
		want Behavior
	}{
		{"content pet idles", fed(), BehaviorIdle},
		{"hungry", Input{Satiety: 5, Mood: 100, Energy: 100, Cleanliness: 100}, BehaviorEat},
		{"bored", Input{Satiety: 100, Mood: 5, Energy: 100, Cleanliness: 100}, BehaviorPlay},
		{"tired", Input{Satiety: 100, Mood: 100, Energy: 5, Cleanliness: 100}, BehaviorSleep},
		{"dirty", Input{Satiety: 100, Mood: 100, Energy: 100, Cleanliness: 5}, BehaviorWash},
		// FR-AI-02: вибір залежить від кількох показників одразу — найсильніша потреба перемагає.
		{"starving beats slightly dirty", Input{Satiety: 0, Mood: 100, Energy: 100, Cleanliness: 60}, BehaviorEat},
	}
	for _, tt := range tests {
		if got := b.Decide(tt.in); got != tt.want {
			t.Errorf("%s: Decide = %s, want %s (scores %v)", tt.name, got, tt.want, b.Evaluate(tt.in).Scores)
		}
	}
}

func TestUtilityBrain_TraitsChangeTheChoice(t *testing.T) {
	// Однаково голодний і брудний: ненажера хоче їсти, сором'язливий — митися.
	b := NewUtilityBrain(1)
	in := Input{Satiety: 35, Mood: 100, Energy: 100, Cleanliness: 30}
	in.Traits = Traits{TraitGlutton: 1}
	if got := b.Decide(in); got != BehaviorEat {
		t.Errorf("glutton: %s (scores %v), want %s", got, b.Evaluate(in).Scores, BehaviorEat)
	}
	in.Traits = Traits{TraitShy: 1}
	if got := b.Decide(in); got != BehaviorWash {
		t.Errorf("shy: %s (scores %v), want %s", got, b.Evaluate(in).Scores, BehaviorWash)
	}
}

func TestUtilityBrain_Evaluate(t *testing.T) {
	b := NewUtilityBrain(42)
	d := b.Evaluate(Input{Satiety: 10, Mood: 50, Energy: 50, Cleanliness: 50})
	if len(d.Scores) != 5 || d.Scores[BehaviorIdle] != b.IdleThreshold {
		t.Fatalf("scores = %v, want idle threshold and 4 behaviours", d.Scores)
	}
	for beh, s := range d.Scores {
		if s > d.Scores[d.Behavior] {
			t.Errorf("%s scored %v above the chosen %s (%v)", beh, s, d.Behavior, d.Scores[d.Behavior])
		}
	}
	// Випадковий шум обмежений Jitter: він лише розводить майже рівні варіанти.
	pure := HungerConsideration{}.Score(Input{Satiety: 10, Mood: 50})
	if got := d.Scores[BehaviorEat]; got < pure || got > pure+b.Jitter {
		t.Errorf("eat score %v outside [%v, %v]", got, pure, pure+b.Jitter)
	}
}

func TestUtilityBrain_IsReproducible(t *testing.T) {
	// FR-AI-03: однаковий глобальний seed і однаковий стан — однаковий вибір.
	in := Input{Satiety: 40, Mood: 40, Energy: 40, Cleanliness: 40, Traits: GenerateTraits(7), Seed: 99}
	first := NewUtilityBrain(42).Evaluate(in)
	for range 50 {
		again := NewUtilityBrain(42).Evaluate(in)
		for beh, s := range first.Scores {
			if again.Scores[beh] != s {
				t.Fatalf("score of %s changed: %v vs %v", beh, s, again.Scores[beh])
			}
		}
	}
	// Дробові залишки після лінивого перерахунку не змінюють вибору (показники округлюються).
	shifted := in
	shifted.Satiety += 0.3
	if NewUtilityBrain(42).Evaluate(shifted).Scores[BehaviorEat] != first.Scores[BehaviorEat] {
		t.Error("sub-unit stat changes must not change the decision")
	}
	// Інший seed улюбленця дає інший шум.
	other := in
	other.Seed = 100
	if NewUtilityBrain(42).Evaluate(other).Scores[BehaviorEat] == first.Scores[BehaviorEat] {
		t.Error("a different pet seed should change the jitter")
	}
}

func TestUtilityBrain_CustomConsiderations(t *testing.T) {
	b := NewUtilityBrain(1, DirtConsideration{})
	d := b.Evaluate(Input{Satiety: 0, Cleanliness: 0})
	if d.Behavior != BehaviorWash || len(d.Scores) != 2 {
		t.Errorf("decision = %+v, want only wash considered", d)
	}
}

func TestUtilityBrain_ReactionFor(t *testing.T) {
	b := NewUtilityBrain(42)
	tests := []struct {
		name   string
		mood   float64
		traits Traits
		want   Emotion
	}{
		{"good mood", 60, Traits{TraitPlayful: 1}, EmotionHappy},
		{"neutral mood", 45, Traits{TraitPlayful: 1}, EmotionCalm},
		{"bad mood", 29, Traits{TraitPlayful: 1}, EmotionGrumpy},
		{"shy pet in neutral mood", 45, Traits{TraitShy: 1}, EmotionShy},
		{"shy pet in good mood is still happy", 80, Traits{TraitShy: 1}, EmotionHappy},
	}
	for _, tt := range tests {
		in := Input{Satiety: 50, Mood: tt.mood, Energy: 50, Cleanliness: 50, Traits: tt.traits}
		r := b.ReactionFor(in, EventFeed)
		if r.Emotion != tt.want {
			t.Errorf("%s: emotion = %s, want %s", tt.name, r.Emotion, tt.want)
		}
		if r.Event != EventFeed || r.Trait != tt.traits.Dominant() || r.Behavior != b.Decide(in) {
			t.Errorf("%s: reaction = %+v", tt.name, r)
		}
	}
}
