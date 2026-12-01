package brain

import (
	"cmp"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
)

type Trait string

const (
	TraitPlayful Trait = "playful"
	TraitLazy    Trait = "lazy"
	TraitGlutton Trait = "glutton"
	TraitShy     Trait = "shy"
)

var AllTraits = []Trait{TraitGlutton, TraitLazy, TraitPlayful, TraitShy}

const (
	EventFeed  Event = "feed"
	EventPlay  Event = "play"
	EventSleep Event = "sleep"
	EventWash  Event = "wash"
)

const (
	DriftStep       = 0.02
	NeglectLevel    = 20.0
	OvereatingLevel = 70.0
)

var careDrift = map[Event]map[Trait]float64{
	EventFeed:  {TraitGlutton: 0.5},
	EventPlay:  {TraitPlayful: 1, TraitLazy: -0.5, TraitShy: -0.5},
	EventSleep: {TraitLazy: 1, TraitPlayful: -0.5},
	EventWash:  {TraitShy: -0.25},
}

type Traits map[Trait]float64

func GenerateTraits(seed uint64) Traits {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	t := make(Traits, len(AllTraits))
	for _, tr := range AllTraits {
		t[tr] = float64(rng.IntN(101)) / 100
	}
	return t
}

func (t Traits) Weight(tr Trait) float64 { return t[tr] }

func (t Traits) Dominant() Trait {
	keys := slices.Sorted(maps.Keys(t))
	if len(keys) == 0 {
		return ""
	}
	best := keys[0]
	for _, k := range keys[1:] {
		if cmp.Compare(t[k], t[best]) > 0 {
			best = k
		}
	}
	return best
}

func (t Traits) Drift(ev Event, before Input) Traits {
	delta := maps.Clone(careDrift[ev])
	if delta == nil {
		delta = make(map[Trait]float64)
	}
	if ev == EventFeed && before.Satiety >= OvereatingLevel {
		delta[TraitGlutton] += 0.5
	}
	if neglected(before) {
		delta[TraitShy] += 1
	}
	out := make(Traits, len(AllTraits))
	for _, tr := range AllTraits {
		out[tr] = t[tr]
	}
	for tr, d := range delta {
		out[tr] = clampWeight(out[tr] + d*DriftStep)
	}
	return out
}

func neglected(in Input) bool {
	return min(in.Satiety, in.Mood, in.Energy, in.Cleanliness) < NeglectLevel
}

func clampWeight(v float64) float64 {
	return math.Round(min(max(v, 0), 1)*1000) / 1000
}
