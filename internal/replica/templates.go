package replica

import (
	"math/rand/v2"
	"strings"

	"github.com/voloshmiak/tamagochi/internal/brain"
)

type TemplateSet map[string]map[brain.Event][]string

var _ Templates = TemplateSet{}

var DefaultTemplates = TemplateSet{
	LangUK: {
		brain.EventFeed: {
			"Ням-ням! Дякую, {name} тепер ситий і щасливий.",
			"Смакота! {name} облизується від задоволення.",
			"Оце так частування! {name} вдячно муркоче.",
		},
		brain.EventPlay: {
			"Ура, граємо! {name} обожнює такі забави.",
			"Ще, ще разочок! {name} тільки розігрався.",
			"Як весело! {name} радісно стрибає довкола.",
		},
		brain.EventSleep: {
			"Солодких снів… {name} позіхає й згортається клубочком.",
			"Хр-р-р… {name} вже бачить кольорові сни.",
			"Дякую за ковдру, {name} трохи подрімає.",
		},
		brain.EventWash: {
			"Бульк! {name} тепер чистенький і пахне квітами.",
			"Як приємно бути чистим! {name} аж сяє.",
			"Пінка, бульбашки, чистота — {name} задоволений.",
		},
		"": {
			"{name} радіє, що ти поруч.",
		},
	},
	LangEN: {
		brain.EventFeed: {
			"Yum! Thank you, {name} is full and happy.",
			"Delicious! {name} licks their lips.",
			"What a treat! {name} purrs with joy.",
		},
		brain.EventPlay: {
			"Yay, playtime! {name} loves this game.",
			"Again, again! {name} is just warming up.",
			"So much fun! {name} hops around happily.",
		},
		brain.EventSleep: {
			"Sweet dreams… {name} yawns and curls up.",
			"Zzz… {name} is already dreaming.",
			"Thanks for the blanket, {name} will take a nap.",
		},
		brain.EventWash: {
			"Splash! {name} is squeaky clean now.",
			"Feels great to be clean! {name} is shining.",
			"Foam, bubbles, clean fur — {name} is pleased.",
		},
		"": {
			"{name} is glad you are here.",
		},
	},
}

func (t TemplateSet) Pick(req Request) string {
	byEvent := t[NormalizeLang(req.Lang)]
	lines := byEvent[req.Reaction.Event]
	if len(lines) == 0 {
		lines = byEvent[""]
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.ReplaceAll(lines[rand.IntN(len(lines))], namePlaceholder, req.PetName)
}
