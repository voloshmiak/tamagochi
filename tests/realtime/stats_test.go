package main

import (
	"strings"
	"testing"
	"time"
)

func TestPercentile(t *testing.T) {
	var values []time.Duration
	for i := 1; i <= 100; i++ {
		values = append(values, time.Duration(i)*time.Millisecond)
	}
	for p, want := range map[float64]time.Duration{50: 50 * time.Millisecond, 95: 95 * time.Millisecond, 99: 99 * time.Millisecond, 100: 100 * time.Millisecond} {
		if got := percentile(values, p); got != want {
			t.Errorf("p%.0f = %v, want %v", p, got, want)
		}
	}
	if percentile(nil, 95) != 0 || percentile([]time.Duration{7}, 99) != 7 {
		t.Error("edge cases")
	}
}

func TestSummarize_PassesOnlyIfEverySampleFits(t *testing.T) {
	sc := scenario{title: "test", threshold: time.Second}
	ok := summarize(sc, []sample{{event: 10 * time.Millisecond}, {event: time.Second}})
	if !ok.pass || ok.event.max != time.Second || ok.event.p50 != 10*time.Millisecond {
		t.Errorf("report = %+v, want pass", ok)
	}
	bad := summarize(sc, []sample{{event: 10 * time.Millisecond}, {event: time.Second + time.Millisecond}})
	if bad.pass {
		t.Error("one sample above the threshold must fail the requirement")
	}
	if summarize(sc, nil).pass {
		t.Error("no samples must not count as a pass")
	}
	if !strings.Contains(ok.markdown("https://x"), "| дія → подія у WebSocket |") || !strings.Contains(bad.text(), "НЕ виконано") {
		t.Error("report formatting")
	}
}
