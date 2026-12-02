package engine

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/voloshmiak/tamagochi/internal/replica"
)

var replicaBuckets = []float64{0.5, 1, 2, 3, 5, 8, 10, 15, 30}

type ReplicaMetrics struct {
	mu      sync.Mutex
	buckets map[replica.Source][]int
	count   map[replica.Source]int
	sum     map[replica.Source]float64
	stale   int
}

func NewReplicaMetrics() *ReplicaMetrics {
	return &ReplicaMetrics{
		buckets: make(map[replica.Source][]int),
		count:   make(map[replica.Source]int),
		sum:     make(map[replica.Source]float64),
	}
}

func (m *ReplicaMetrics) Observe(source replica.Source, latency time.Duration) {
	if m == nil {
		return
	}
	s := latency.Seconds()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.buckets[source] == nil {
		m.buckets[source] = make([]int, len(replicaBuckets))
	}
	for i, le := range replicaBuckets {
		if s <= le {
			m.buckets[source][i]++
		}
	}
	m.count[source]++
	m.sum[source] += s
}

func (m *ReplicaMetrics) Stale() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stale++
}

func (m *ReplicaMetrics) WriteText(w io.Writer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := fmt.Fprintln(w, "# TYPE pet_engine_replica_seconds histogram"); err != nil {
		return err
	}
	for _, src := range slices.Sorted(maps.Keys(m.count)) {
		for i, le := range replicaBuckets {
			if _, err := fmt.Fprintf(w, "pet_engine_replica_seconds_bucket{source=%q,le=\"%g\"} %d\n", src, le, m.buckets[src][i]); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "pet_engine_replica_seconds_bucket{source=%q,le=\"+Inf\"} %d\npet_engine_replica_seconds_sum{source=%q} %g\npet_engine_replica_seconds_count{source=%q} %d\n",
			src, m.count[src], src, m.sum[src], src, m.count[src]); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "# TYPE pet_engine_replica_stale_total counter\npet_engine_replica_stale_total %d\n", m.stale)
	return err
}
