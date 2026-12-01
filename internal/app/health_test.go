package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadyAllOK(t *testing.T) {
	ok := func(context.Context) error { return nil }
	rec := httptest.NewRecorder()
	readyHandler([]HealthCheck{{"postgres", ok}, {"redis", ok}})(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body readyBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" || body.Checks["postgres"] != "ok" || body.Checks["redis"] != "ok" {
		t.Fatalf("body = %+v", body)
	}
}

func TestReadyDependencyDown(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("connection refused: secret host 10.0.0.5") }
	rec := httptest.NewRecorder()
	readyHandler([]HealthCheck{{"postgres", down}, {"redis", ok}})(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var body readyBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "fail" || body.Checks["postgres"] != "fail" || body.Checks["redis"] != "ok" {
		t.Fatalf("body = %+v", body)
	}
	// текст помилки (адреси, паролі) не має потрапити у відповідь
	if got := rec.Body.String(); strings.Contains(got, "secret") || strings.Contains(got, "10.0.0.5") {
		t.Fatalf("error details leaked: %s", got)
	}
}
