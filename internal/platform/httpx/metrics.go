package httpx

import (
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Метрики HTTP у форматі Prometheus (NFR-MNT-05) без сторонньої бібліотеки:
//
//	http_requests_total{method,route,status}        — лічильник запитів
//	http_request_duration_seconds{method,route}      — гістограма тривалості
//
// route — шаблон маршруту chi (/api/v1/players/{userId}/pet), а не сирий шлях,
// щоб кількість рядів не росла з кожним новим id.

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

type requestKey struct {
	method, route, status string
}

type routeKey struct {
	method, route string
}

type histogram struct {
	buckets []uint64 // кількість спостережень ≤ межі кошика (не накопичена)
	sum     float64
	count   uint64
}

type HTTPMetrics struct {
	mu        sync.Mutex
	requests  map[requestKey]uint64
	durations map[routeKey]*histogram
	// skip — маршрути без метрик і логів доступу: перевірки здоров'я й WebSocket
	skip map[string]bool
}

func NewHTTPMetrics(skipPaths ...string) *HTTPMetrics {
	m := &HTTPMetrics{
		requests:  make(map[requestKey]uint64),
		durations: make(map[routeKey]*histogram),
		skip:      make(map[string]bool),
	}
	for _, p := range skipPaths {
		m.skip[p] = true
	}
	return m
}

// Middleware рахує запити й пише один структурований рядок логу на запит.
// Ставиться перед Recoverer, щоб паніка теж потрапила в статистику як 500.
func (m *HTTPMetrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.skip[r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			took := time.Since(start)
			route := "unmatched"
			if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePattern() != "" {
				route = rctx.RoutePattern()
			}
			m.observe(r.Method, route, rec.status, took)

			level := slog.LevelInfo
			if rec.status >= 500 {
				level = slog.LevelError
			}
			slog.Log(r.Context(), level, "http request",
				"request_id", middleware.GetReqID(r.Context()),
				"method", r.Method,
				"route", route,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", float64(took.Microseconds())/1000,
				"bytes", rec.bytes,
			)
		}()
		next.ServeHTTP(rec, r)
	})
}

func (m *HTTPMetrics) observe(method, route string, status int, took time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[requestKey{method, route, strconv.Itoa(status)}]++
	h := m.durations[routeKey{method, route}]
	if h == nil {
		h = &histogram{buckets: make([]uint64, len(durationBuckets))}
		m.durations[routeKey{method, route}] = h
	}
	s := took.Seconds()
	for i, le := range durationBuckets {
		if s <= le {
			h.buckets[i]++
			break
		}
	}
	h.sum += s
	h.count++
}

// ServeHTTP віддає метрики HTTP і рантайму Go для Prometheus.
func (m *HTTPMetrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	m.WriteText(w)
	WriteRuntimeMetrics(w)
}

func (m *HTTPMetrics) WriteText(w io.Writer) {
	m.mu.Lock()
	requests := maps.Clone(m.requests)
	durations := make(map[routeKey]histogram, len(m.durations))
	for k, h := range m.durations {
		durations[k] = histogram{buckets: slices.Clone(h.buckets), sum: h.sum, count: h.count}
	}
	m.mu.Unlock()

	fmt.Fprintln(w, "# HELP http_requests_total HTTP requests by method, route and status code.")
	fmt.Fprintln(w, "# TYPE http_requests_total counter")
	keys := slices.SortedFunc(maps.Keys(requests), func(a, b requestKey) int {
		return compareStrings(a.route+a.method+a.status, b.route+b.method+b.status)
	})
	for _, k := range keys {
		fmt.Fprintf(w, "http_requests_total{method=%q,route=%q,status=%q} %d\n", k.method, k.route, k.status, requests[k])
	}

	fmt.Fprintln(w, "# HELP http_request_duration_seconds HTTP request duration.")
	fmt.Fprintln(w, "# TYPE http_request_duration_seconds histogram")
	routes := slices.SortedFunc(maps.Keys(durations), func(a, b routeKey) int {
		return compareStrings(a.route+a.method, b.route+b.method)
	})
	for _, k := range routes {
		h := durations[k]
		var cumulative uint64
		for i, le := range durationBuckets {
			cumulative += h.buckets[i]
			fmt.Fprintf(w, "http_request_duration_seconds_bucket{method=%q,route=%q,le=%q} %d\n", k.method, k.route, strconv.FormatFloat(le, 'g', -1, 64), cumulative)
		}
		fmt.Fprintf(w, "http_request_duration_seconds_bucket{method=%q,route=%q,le=\"+Inf\"} %d\n", k.method, k.route, h.count)
		fmt.Fprintf(w, "http_request_duration_seconds_sum{method=%q,route=%q} %g\n", k.method, k.route, h.sum)
		fmt.Fprintf(w, "http_request_duration_seconds_count{method=%q,route=%q} %d\n", k.method, k.route, h.count)
	}
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

var processStart = time.Now()

// WriteRuntimeMetrics дописує базові метрики процесу Go (горутини, пам'ять, час роботи).
func WriteRuntimeMetrics(w io.Writer) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	fmt.Fprintln(w, "# TYPE go_goroutines gauge")
	fmt.Fprintf(w, "go_goroutines %d\n", runtime.NumGoroutine())
	fmt.Fprintln(w, "# TYPE go_memstats_heap_alloc_bytes gauge")
	fmt.Fprintf(w, "go_memstats_heap_alloc_bytes %d\n", ms.HeapAlloc)
	fmt.Fprintln(w, "# TYPE go_memstats_sys_bytes gauge")
	fmt.Fprintf(w, "go_memstats_sys_bytes %d\n", ms.Sys)
	fmt.Fprintln(w, "# TYPE process_uptime_seconds gauge")
	fmt.Fprintf(w, "process_uptime_seconds %g\n", time.Since(processStart).Seconds())
}

// statusRecorder запам'ятовує код відповіді й розмір тіла.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wroteHeader {
		r.status = code
		r.wroteHeader = true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wroteHeader = true
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap дає http.ResponseController дістатися до справжнього ResponseWriter (Flush, дедлайни).
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
