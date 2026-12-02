package replica

import (
	"strings"
	"testing"

	"github.com/voloshmiak/tamagochi/internal/brain"
)

func TestBuildPromptFillsEveryPart(t *testing.T) {
	for _, lang := range []string{LangUK, LangEN} {
		pb := phrasebooks[lang]
		for ev := range pb.events {
			for em := range pb.emotions {
				for tr := range pb.traits {
					for wi := range pb.wishes {
						p := BuildPrompt(PromptInput{PetName: "Liza", Lang: lang, Reaction: brain.Reaction{Event: ev, Emotion: em, Trait: tr, Behavior: wi}})
						if strings.Contains(p.User, "%!") || strings.Contains(p.User, "  ") || strings.Contains(p.User, ". .") {
							t.Fatalf("%s: broken user prompt %q", lang, p.User)
						}
						for _, part := range []string{pb.events[ev], pb.emotions[em], pb.traits[tr], pb.wishes[wi], "Liza"} {
							if !strings.Contains(p.User, part) {
								t.Fatalf("%s: %q missing in %q", lang, part, p.User)
							}
						}
					}
				}
			}
		}
	}
}

func TestPromptForbidsNamesAndListing(t *testing.T) {
	cases := map[string][]string{
		LangUK: {"не називай себе на ім'я", "Не перелічуй"},
		LangEN: {"do not say your own name", "Do not list"},
	}
	for lang, wants := range cases {
		sys := BuildPrompt(PromptInput{Lang: lang}).System
		for _, w := range wants {
			if !strings.Contains(sys, w) {
				t.Errorf("%s system prompt lacks %q", lang, w)
			}
		}
	}
}

func TestCacheKeyIncludesPromptVersion(t *testing.T) {
	key := CacheKey(Request{Lang: LangEN, Reaction: brain.Reaction{Event: brain.EventPlay, Trait: brain.TraitShy}})
	if want := "replica:cache:" + PromptVersion + ":en:"; !strings.HasPrefix(key, want) {
		t.Fatalf("key = %q, want prefix %q", key, want)
	}
}
