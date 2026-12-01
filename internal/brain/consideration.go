package brain

import "math"

type Behavior string

const (
	BehaviorIdle  Behavior = "idle"
	BehaviorEat   Behavior = "want_eat"
	BehaviorPlay  Behavior = "want_play"
	BehaviorSleep Behavior = "want_sleep"
	BehaviorWash  Behavior = "want_wash"
)

type Input struct {
	Satiety     float64
	Mood        float64
	Energy      float64
	Cleanliness float64
	Traits      Traits
	Seed        uint64
}

type Consideration interface {
	Behavior() Behavior
	Score(in Input) float64
}

func need(stat float64) float64 { return 1 - min(max(stat, 0), 100)/100 }

func boost(weight, k float64) float64 { return 1 + k*weight }

type HungerConsideration struct{}

func (HungerConsideration) Behavior() Behavior { return BehaviorEat }
func (HungerConsideration) Score(in Input) float64 {
	n := need(in.Satiety)
	return n * n * boost(in.Traits.Weight(TraitGlutton), 0.5) * boost(need(in.Mood), 0.2)
}

type BoredomConsideration struct{}

func (BoredomConsideration) Behavior() Behavior { return BehaviorPlay }
func (BoredomConsideration) Score(in Input) float64 {
	stamina := 0.4 + 0.6*(1-need(in.Energy))
	return need(in.Mood) * stamina * boost(in.Traits.Weight(TraitPlayful), 0.5) * boost(in.Traits.Weight(TraitShy), -0.3)
}

type TirednessConsideration struct{}

func (TirednessConsideration) Behavior() Behavior { return BehaviorSleep }
func (TirednessConsideration) Score(in Input) float64 {
	return math.Pow(need(in.Energy), 1.5) * boost(in.Traits.Weight(TraitLazy), 0.6) * boost(in.Traits.Weight(TraitPlayful), -0.2)
}

type DirtConsideration struct{}

func (DirtConsideration) Behavior() Behavior { return BehaviorWash }
func (DirtConsideration) Score(in Input) float64 {
	return 0.8 * need(in.Cleanliness) * boost(in.Traits.Weight(TraitShy), 0.3)
}

func DefaultConsiderations() []Consideration {
	return []Consideration{
		HungerConsideration{},
		BoredomConsideration{},
		TirednessConsideration{},
		DirtConsideration{},
	}
}
