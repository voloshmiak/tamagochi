package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/voloshmiak/tamagochi/internal/config"
	"github.com/voloshmiak/tamagochi/internal/engine"
	"github.com/voloshmiak/tamagochi/internal/pets"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
	"github.com/voloshmiak/tamagochi/internal/queue"
	"github.com/voloshmiak/tamagochi/internal/replica"
)

type Worker struct {
	worker  *queue.Worker
	replica *replica.Service
	lines   *engine.ReplicaMetrics
	metrics *queue.Metrics
	addr    string
	closers []func() error
}

func (w *Worker) addCloser(f func() error) { w.closers = append(w.closers, f) }

func (w *Worker) Close() error {
	var errs []error
	for i := len(w.closers) - 1; i >= 0; i-- {
		errs = append(errs, w.closers[i]())
	}
	return errors.Join(errs...)
}

func NewWorker(ctx context.Context, cfg config.Config, c clock.Clock) (*Worker, error) {
	if cfg.DatabaseURL == "" || cfg.RedisURL == "" {
		return nil, errors.New("pet-engine needs DATABASE_URL and REDIS_URL")
	}
	w := &Worker{metrics: queue.NewMetrics(), addr: cfg.MetricsAddr}
	st, err := openStorage(ctx, cfg, c, w)
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	enq := queue.NewAsynqEnqueuer(st.redis)
	w.addCloser(enq.Close)
	w.worker = queue.NewWorker(st.redis, cfg.WorkerConcurrency, w.metrics)
	w.replica = newReplicaService(cfg, st.redis, c)
	w.lines = engine.NewReplicaMetrics()
	notifier := engine.Notifier{Queue: enq}
	petSvc := pets.NewService(pets.Deps{Pets: st.pets, Inventory: st.inventory, Tx: st.tx, Clock: c})
	engine.New(engine.Deps{
		Pets:    st.pets,
		Trades:  newTradeService(st, petSvc, nil, notifier, c),
		Notify:  newNotifyService(cfg, st, c),
		Queue:   enq,
		Users:   engine.UserNicknames{Users: st.users},
		Clock:   c,
		Replica: w.replica,
		Metrics: w.lines,
		Broker:  st.broker,
	}).Register(w.worker)
	return w, nil
}

func (w *Worker) Metrics() *queue.Metrics { return w.metrics }

func (w *Worker) Run(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(rw http.ResponseWriter, r *http.Request) {
		w.metrics.ServeHTTP(rw, r)
		_ = w.lines.WriteText(rw)
		_ = replica.WriteBudgetMetrics(r.Context(), rw, w.replica.Budget())
		httpx.WriteRuntimeMetrics(rw)
	})
	mux.HandleFunc("GET /healthz", func(rw http.ResponseWriter, _ *http.Request) {
		if err := w.worker.Ping(); err != nil {
			http.Error(rw, err.Error(), http.StatusServiceUnavailable)
			return
		}
		rw.WriteHeader(http.StatusOK)
	})
	srv := &http.Server{Addr: w.addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 2)
	go func() {
		slog.Info("pet-engine metrics listening", "addr", w.addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("metrics server: %w", err)
		}
	}()
	go func() { errCh <- w.worker.Run(ctx) }()

	var err error
	select {
	case err = <-errCh:
	case <-ctx.Done():
		err = <-errCh
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(err, srv.Shutdown(shutdownCtx))
}

func EnqueuePing(ctx context.Context, cfg config.Config, c clock.Clock) error {
	if cfg.RedisURL == "" {
		return errors.New("REDIS_URL is required to enqueue a task")
	}
	client, err := OpenRedis(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer client.Close()
	enq := queue.NewAsynqEnqueuer(client)
	defer enq.Close()
	return enq.Enqueue(ctx, engine.PingTask(c.Now()))
}
