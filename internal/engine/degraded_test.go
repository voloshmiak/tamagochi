package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/notify"
	"github.com/voloshmiak/tamagochi/internal/pets"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/ratelimit"
	"github.com/voloshmiak/tamagochi/internal/queue"
	"github.com/voloshmiak/tamagochi/internal/realtime"
	"github.com/voloshmiak/tamagochi/internal/replica"
)

// NFR-REL-03 на рівні воркера pet-engine: коли LLM або push-сервіс недоступні, задачі
// реплік усе одно доставляють шаблонну репліку вчасно, а невдалий push лише повторюється
// й не блокує черги.

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type downSender struct {
	mu    sync.Mutex
	calls int
}

func (s *downSender) Send(context.Context, notify.Subscription, notify.Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return errors.New("push service unavailable")
}

func (s *downSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

type hangingLLM struct{}

func (hangingLLM) Generate(ctx context.Context, _ replica.Prompt) (replica.Completion, error) {
	<-ctx.Done()
	return replica.Completion{}, ctx.Err()
}

type names map[string]string

func (n names) Nickname(_ context.Context, id string) (string, error) { return n[id], nil }

type world struct {
	engine *Engine
	clk    *clock.Manual
	broker *realtime.MemoryBroker
	sender *downSender
	queue  *queue.Memory
	notify *notify.Service
}

func newWorld(t *testing.T, llm replica.Provider) *world {
	t.Helper()
	w := &world{
		clk:    clock.NewManual(t0),
		broker: realtime.NewMemoryBroker(),
		sender: &downSender{},
		// повтори без пауз, щоб тест не чекав 10, 20, 40… секунд
		queue: queue.NewMemory(nil, func(int) time.Duration { return 0 }),
	}
	t.Cleanup(func() { _ = w.queue.Close() })

	petsRepo := pets.NewMemoryPetRepository()
	pet, _ := pets.NewPet("pet-1", "owner", "Bublyk", "cat", brain.GenerateTraits(1), t0)
	_ = petsRepo.Create(context.Background(), pet)

	w.notify = notify.NewService(notify.Deps{
		Subscriptions: notify.NewMemorySubscriptions(),
		Preferences:   notify.NewMemoryPreferences(),
		Counter:       ratelimit.NewMemory(w.clk),
		Sender:        w.sender,
		Clock:         w.clk,
		PublicKey:     "key",
	})
	_ = w.notify.Subscribe(context.Background(), notify.Subscription{UserID: "owner", Endpoint: "https://push.test/owner", P256dh: "p", Auth: "a"})

	w.engine = New(Deps{
		Pets:    petsRepo,
		Notify:  w.notify,
		Queue:   w.queue,
		Users:   names{"friend": "Olya"},
		Clock:   w.clk,
		Replica: replica.NewService(replica.Deps{Provider: llm}),
		Broker:  w.broker,
		Metrics: NewReplicaMetrics(),
	})
	w.engine.Register(w.queue)
	return w
}

func (w *world) listen(t *testing.T) <-chan []byte {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ch, stop := w.broker.Subscribe(ctx, realtime.PetTopic("owner"))
	t.Cleanup(stop)
	return ch
}

func replicaFrom(t *testing.T, ch <-chan []byte, within time.Duration) ReplicaMessage {
	t.Helper()
	select {
	case raw := <-ch:
		var msg struct {
			Type string         `json:"type"`
			Data ReplicaMessage `json:"data"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != realtime.TypeReplica {
			t.Fatalf("message %s: %v", raw, err)
		}
		return msg.Data
	case <-time.After(within):
		t.Fatalf("no replica within %v", within)
	}
	return ReplicaMessage{}
}

func feedReaction() brain.Reaction {
	return brain.Reaction{Event: brain.EventFeed, Emotion: brain.EmotionHappy, Trait: brain.TraitGlutton}
}

func TestReplicaTask_LLMUnavailable(t *testing.T) {
	w := newWorld(t, replica.Unavailable{})
	ch := w.listen(t)

	if err := w.queue.Enqueue(context.Background(), ReplicaTask(ReplicaPayload{OwnerID: "owner", Reaction: feedReaction(), RequestedAt: t0})); err != nil {
		t.Fatal(err)
	}
	msg := replicaFrom(t, ch, 2*time.Second)
	if msg.Source != replica.SourceTemplate || msg.Text == "" || msg.Event != brain.EventFeed {
		t.Errorf("replica = %+v, want a template line for feed", msg)
	}
}

func TestReplicaTask_HangingLLMStillMeetsDeadline(t *testing.T) {
	w := newWorld(t, hangingLLM{})
	ch := w.listen(t)
	// Дію виконано 8,7 с тому: до дедлайну 10 с (мінус 1 с на доставку) лишилося 0,3 с.
	w.clk.Advance(8700 * time.Millisecond)

	start := time.Now()
	_ = w.queue.Enqueue(context.Background(), ReplicaTask(ReplicaPayload{OwnerID: "owner", Reaction: feedReaction(), RequestedAt: t0}))
	msg := replicaFrom(t, ch, 2*time.Second)
	if msg.Source != replica.SourceTemplate {
		t.Errorf("source = %s, want template after the LLM timed out", msg.Source)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("replica took %v, want it right after the remaining 0.3 s", took)
	}
}

func TestReplicaTask_StaleIsDropped(t *testing.T) {
	w := newWorld(t, replica.Unavailable{})
	ch := w.listen(t)
	w.clk.Advance(2 * time.Minute)
	_ = w.queue.Enqueue(context.Background(), ReplicaTask(ReplicaPayload{OwnerID: "owner", Reaction: feedReaction(), RequestedAt: t0}))
	w.queue.Wait()
	select {
	case raw := <-ch:
		t.Fatalf("stale replica delivered: %s", raw)
	default:
	}
	if dead := w.queue.Dead(); len(dead) != 0 {
		t.Error("a stale replica is skipped, not failed")
	}
}

func TestNotifyTask_PushDownIsRetriedThenGivenUp(t *testing.T) {
	w := newWorld(t, replica.Unavailable{})
	task := NotifyTask(NotifyPayload{Kind: notify.KindFriendRequest, UserID: "owner", FromUserID: "friend"})
	if err := w.queue.Enqueue(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	w.queue.Wait()

	// Кожна спроба дійшла до push-сервісу, після MaxAttempts задача пішла в dead queue.
	if got := w.sender.count(); got != queue.MaxAttempts {
		t.Errorf("push attempts = %d, want %d", got, queue.MaxAttempts)
	}
	if dead := w.queue.Dead(); len(dead) != 1 || dead[0].Type != queue.TaskNotify {
		t.Errorf("dead queue = %v, want the notify task", dead)
	}
}

func TestQueue_PushOutageDoesNotBlockReplicas(t *testing.T) {
	w := newWorld(t, replica.Unavailable{})
	ch := w.listen(t)
	ctx := context.Background()

	// Шквал сповіщень, які не можуть бути доставлені, і водночас — дія гравця.
	// Кожне сповіщення — іншому гравцю: так денний ліміт 5 push на гравця не втручається в підрахунок.
	for i := range 20 {
		user := fmt.Sprintf("player%d", i)
		_ = w.notify.Subscribe(ctx, notify.Subscription{UserID: user, Endpoint: "https://push.test/" + user, P256dh: "p", Auth: "a"})
		_ = w.queue.Enqueue(ctx, NotifyTask(NotifyPayload{Kind: notify.KindFriendRequest, UserID: user, FromUserID: "friend"}))
	}
	_ = w.queue.Enqueue(ctx, ReplicaTask(ReplicaPayload{OwnerID: "owner", Reaction: feedReaction(), RequestedAt: t0}))

	if msg := replicaFrom(t, ch, 2*time.Second); msg.Source != replica.SourceTemplate {
		t.Errorf("replica source = %s", msg.Source)
	}
	w.queue.Wait()
	if n := len(w.queue.Dead()); n != 20 {
		t.Errorf("dead notify tasks = %d, want 20", n)
	}
}

func TestLowStatTask_PushDownDoesNotLoseThePet(t *testing.T) {
	w := newWorld(t, replica.Unavailable{})
	// 11 год без догляду: ситість нижче 20 — час нагадати, але push-сервіс лежить.
	w.clk.Advance(11 * time.Hour)
	_ = w.queue.Enqueue(context.Background(), LowStatTask("owner", t0, w.clk.Now()))
	w.queue.Wait()
	if w.sender.count() == 0 {
		t.Fatal("low-stat reminder was never attempted")
	}
	// Стан улюбленця не залежить від сповіщення: він і далі перераховується ліниво.
	p, err := w.engine.d.Pets.ByOwner(context.Background(), "owner")
	if err != nil || p.Name != "Bublyk" {
		t.Fatalf("pet = %+v, %v", p, err)
	}
}
