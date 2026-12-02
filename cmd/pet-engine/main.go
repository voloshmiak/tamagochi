package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	"github.com/SherClockHolmes/webpush-go"

	"github.com/voloshmiak/tamagochi/internal/app"
	"github.com/voloshmiak/tamagochi/internal/config"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/logx"
)

const usage = `usage: pet-engine [command]

commands:
  (none)  run the background worker
  ping    enqueue a test task and exit
  llm     send a test prompt to the configured LLM provider and print the reply
  vapid   print a new VAPID key pair for web push`

func main() {
	logx.Setup("pet-engine")
	if err := run(os.Args[1:]); err != nil {
		slog.Error("pet-engine stopped", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	if cmd == "vapid" {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			return err
		}
		fmt.Printf("VAPID_PUBLIC_KEY=%s\nVAPID_PRIVATE_KEY=%s\n", pub, priv)
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "":
	case "ping":
		if err := app.EnqueuePing(ctx, cfg, clock.System{}); err != nil {
			return err
		}
		slog.Info("ping task enqueued")
		return nil
	case "llm":
		c, err := app.CheckLLM(ctx, cfg, "You are a small virtual pet. Answer with one short friendly sentence.", "Say hello to your owner.")
		if err != nil {
			return err
		}
		fmt.Printf("provider=%s input_tokens=%d output_tokens=%d\n%s\n", cfg.LLM.Provider, c.InputTokens, c.OutputTokens, c.Text)
		return nil
	default:
		fmt.Fprintln(os.Stderr, usage)
		return fmt.Errorf("unknown command %q", cmd)
	}

	w, err := app.NewWorker(ctx, cfg, clock.System{})
	if err != nil {
		return err
	}
	defer func() {
		if err := w.Close(); err != nil {
			slog.Error("close worker", "err", err)
		}
	}()
	slog.Info("pet-engine started", "concurrency", cfg.WorkerConcurrency)
	return w.Run(ctx)
}
