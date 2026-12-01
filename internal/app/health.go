package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

// HealthCheck — перевірка залежності для /readyz (NFR-REL-01).
type HealthCheck struct {
	Name  string
	Check func(ctx context.Context) error
}

// readyTimeout — скільки чекаємо на всі перевірки разом; моніторинг не має висіти на завислій БД
const readyTimeout = 2 * time.Second

type readyBody struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

// readyHandler відповідає 200, якщо API може обслуговувати гравців (PostgreSQL і Redis відповідають),
// і 503 з назвою залежності, що впала. На відміну від /healthz (процес живий), саме /readyz
// перевіряє зовнішній моніторинг доступності. Текст помилок назовні не віддаємо, лише в лог.
func readyHandler(checks []HealthCheck) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		body := readyBody{Status: "ok", Checks: make(map[string]string, len(checks))}
		status := http.StatusOK
		for _, c := range checks {
			if err := c.Check(ctx); err != nil {
				slog.WarnContext(ctx, "readiness check failed", "check", c.Name, "err", err)
				body.Checks[c.Name] = "fail"
				body.Status = "fail"
				status = http.StatusServiceUnavailable
				continue
			}
			body.Checks[c.Name] = "ok"
		}
		w.Header().Set("Cache-Control", "no-store")
		httpx.JSON(w, status, body)
	}
}
