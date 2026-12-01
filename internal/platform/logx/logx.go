// Package logx налаштовує структуровані логи (NFR-MNT-05): JSON у stdout, один рядок — одна подія.
package logx

import (
	"log/slog"
	"os"
	"strings"
)

// Setup робить JSON-логер типовим для процесу. Кожен рядок отримує поле service,
// тож логи api, pet-engine і migrate легко відфільтрувати. Рівень — з LOG_LEVEL
// (debug, info, warn, error; типово info).
func Setup(service string) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(strings.TrimSpace(os.Getenv("LOG_LEVEL")))); err != nil {
		level = slog.LevelInfo
	}
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	slog.SetDefault(slog.New(h).With("service", service))
}
