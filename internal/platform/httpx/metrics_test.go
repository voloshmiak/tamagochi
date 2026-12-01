package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHTTPMetrics(t *testing.T) {
	m := NewHTTPMetrics("/healthz")
	r := chi.NewRouter()
	r.Use(m.Middleware)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {})
	r.Get("/pets/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Get("/boom", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "x", http.StatusInternalServerError) })

	for _, path := range []string{"/pets/1", "/pets/2", "/boom", "/healthz", "/nope"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	out := httptest.NewRecorder()
	m.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	text := out.Body.String()
	for _, want := range []string{
		`http_requests_total{method="GET",route="/pets/{id}",status="200"} 2`,
		`http_requests_total{method="GET",route="/boom",status="500"} 1`,
		`http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`http_request_duration_seconds_count{method="GET",route="/pets/{id}"} 2`,
		`http_request_duration_seconds_bucket{method="GET",route="/pets/{id}",le="+Inf"} 2`,
		"go_goroutines ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("metrics lack %q\n%s", want, text)
		}
	}
	if strings.Contains(text, "/healthz") {
		t.Errorf("skipped path is counted:\n%s", text)
	}
}
