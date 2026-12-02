package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

type stats struct {
	min, p50, p95, p99, max, mean time.Duration
}

type report struct {
	scenario scenario
	count    int
	event    stats
	request  stats
	visible  stats
	pass     bool
	at       time.Time
}

// percentile — метод найближчого рангу: значення, не менше за яке p% вимірів.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(math.Ceil(p / 100 * float64(len(sorted))))
	return sorted[min(max(rank, 1), len(sorted))-1]
}

func describe(values []time.Duration) stats {
	if len(values) == 0 {
		return stats{}
	}
	s := slices.Clone(values)
	slices.Sort(s)
	var sum time.Duration
	for _, v := range s {
		sum += v
	}
	return stats{
		min: s[0], max: s[len(s)-1], mean: sum / time.Duration(len(s)),
		p50: percentile(s, 50), p95: percentile(s, 95), p99: percentile(s, 99),
	}
}

func summarize(sc scenario, samples []sample) report {
	events := make([]time.Duration, len(samples))
	requests := make([]time.Duration, len(samples))
	visible := make([]time.Duration, len(samples))
	for i, s := range samples {
		events[i], requests[i], visible[i] = s.event, s.request, s.visible
	}
	r := report{scenario: sc, count: len(samples), event: describe(events), request: describe(requests), at: time.Now()}
	checked := r.event
	if sc.visible {
		r.visible = describe(visible)
		checked = r.visible
	}
	// Вимога виконана, якщо навіть найгірший вимір укладається в поріг.
	r.pass = len(samples) > 0 && checked.max <= sc.threshold
	return r
}

// rows — рядки звіту; поріг перевіряється за останнім.
func (r report) rows() []struct {
	name string
	s    stats
} {
	out := []struct {
		name string
		s    stats
	}{{"відповідь API на дію", r.request}, {"дія → подія у WebSocket", r.event}}
	if r.scenario.visible {
		out = append(out, struct {
			name string
			s    stats
		}{"дія → оновлено на екрані", r.visible})
	}
	return out
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f мс", float64(d.Microseconds())/1000) }

func (r report) verdict() string {
	if r.pass {
		return "виконано"
	}
	return "НЕ виконано"
}

func (r report) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-30s %10s %10s %10s %10s %10s %10s\n", "", "min", "p50", "p95", "p99", "max", "середнє")
	row := func(name string, s stats) {
		fmt.Fprintf(&b, "%-30s %10s %10s %10s %10s %10s %10s\n", name, ms(s.min), ms(s.p50), ms(s.p95), ms(s.p99), ms(s.max), ms(s.mean))
	}
	for _, x := range r.rows() {
		row(x.name, x.s)
	}
	fmt.Fprintf(&b, "\nвимірів: %d, вимога: ≤ %v для кожного виміру — %s\n", r.count, r.scenario.threshold, r.verdict())
	return b.String()
}

func (r report) markdown(base string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n### %s\n\n", r.scenario.title)
	fmt.Fprintf(&b, "%s · `%s` · вимірів: %d · вимога ≤ %v · **%s**\n\n", r.at.Format("2006-01-02 15:04"), base, r.count, r.scenario.threshold, r.verdict())
	b.WriteString("| | min | p50 | p95 | p99 | max | середнє |\n|---|---|---|---|---|---|---|\n")
	row := func(name string, s stats) {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n", name, ms(s.min), ms(s.p50), ms(s.p95), ms(s.p99), ms(s.max), ms(s.mean))
	}
	for _, x := range r.rows() {
		row(x.name, x.s)
	}
	return b.String()
}
