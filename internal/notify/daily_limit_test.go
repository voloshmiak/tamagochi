package notify

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// FR-NOT-05: не більше 5 push на добу. Ліміт рахує лише доставлені сповіщення.

// slowSender імітує push-сервіс, що відповідає із затримкою: так кілька доставок одному гравцю
// гарантовано перекриваються в часі, як у воркері з кількома потоками.
type slowSender struct {
	delay time.Duration
	err   error
	mu    sync.Mutex
	sent  int
}

func (s *slowSender) Send(context.Context, Subscription, Notification) error {
	time.Sleep(s.delay)
	if s.err != nil {
		return s.err
	}
	s.mu.Lock()
	s.sent++
	s.mu.Unlock()
	return nil
}

func deliverConcurrently(t *testing.T, f *pushFixture, n int) []Result {
	t.Helper()
	results := make([]Result, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := f.svc.Deliver(context.Background(), lowStat())
			if err != nil {
				res = "error"
			}
			results[i] = res
		}()
	}
	wg.Wait()
	return results
}

// Регресія: коли push-сервіс лежить, одночасні сповіщення одному гравцю займали слоти ліміту
// на час спроби, і частина з них тихо завершувалась як daily_limit, хоча гравець не отримав
// жодного push. Такі задачі не потрапляли на повтор і губилися.
func TestDeliver_OutageDoesNotLookLikeDailyLimit(t *testing.T) {
	f := newPushFixture(t, "https://push.test/a")
	f.svc.d.Sender = &slowSender{delay: 20 * time.Millisecond, err: errors.New("push service unavailable")}

	for i, res := range deliverConcurrently(t, f, 20) {
		if res != "error" {
			t.Errorf("delivery %d = %q while the push service is down, want an error so the worker retries", i, res)
		}
	}
	if n := f.used(t); n != 0 {
		t.Errorf("daily counter = %d after only failed pushes, want 0", n)
	}
}

func TestDeliver_DailyLimitCountsDeliveredPushes(t *testing.T) {
	f := newPushFixture(t, "https://push.test/a")
	sender := &slowSender{}
	f.svc.d.Sender = sender

	for i := range DailyLimit {
		if res, err := f.svc.Deliver(context.Background(), lowStat()); err != nil || res != ResultSent {
			t.Fatalf("push %d = %q, %v; want sent", i+1, res, err)
		}
	}
	// Шостий за добу пропускається й не повторюється.
	if res, err := f.svc.Deliver(context.Background(), lowStat()); err != nil || res != ResultLimited {
		t.Fatalf("6th push = %q, %v; want daily_limit", res, err)
	}
	if sender.sent != DailyLimit || f.used(t) != DailyLimit {
		t.Errorf("sent %d, counter %d; want %d and %d", sender.sent, f.used(t), DailyLimit, DailyLimit)
	}
}

func TestDeliver_FailedPushDoesNotUseTheLimit(t *testing.T) {
	f := newPushFixture(t, "https://push.test/a")
	sender := &slowSender{err: errors.New("down")}
	f.svc.d.Sender = sender
	for range 10 {
		_, _ = f.svc.Deliver(context.Background(), lowStat())
	}
	// Сервіс піднявся — гравець усе ще може отримати свої 5 push.
	sender.err = nil
	for i := range DailyLimit {
		if res, err := f.svc.Deliver(context.Background(), lowStat()); err != nil || res != ResultSent {
			t.Fatalf("push %d after the outage = %q, %v; want sent", i+1, res, err)
		}
	}
}

func TestDeliver_ConcurrentBurstStaysNearTheLimit(t *testing.T) {
	// Сповіщення, які доставляються одночасно, можуть ненадовго перевищити ліміт — це свідомий
	// компроміс: краще зрідка 6-7 push на добу, ніж загубити сповіщення. Але не 20.
	f := newPushFixture(t, "https://push.test/a")
	sender := &slowSender{delay: 5 * time.Millisecond}
	f.svc.d.Sender = sender

	results := deliverConcurrently(t, f, 20)
	sent := 0
	for _, r := range results {
		if r == ResultSent {
			sent++
		}
	}
	if sent < DailyLimit {
		t.Errorf("only %d of 20 pushes sent, want at least the daily limit %d", sent, DailyLimit)
	}
	// Після сплеску ліміт діє.
	if res, _ := f.svc.Deliver(context.Background(), lowStat()); res != ResultLimited {
		t.Errorf("push after the burst = %q, want daily_limit", res)
	}
}
