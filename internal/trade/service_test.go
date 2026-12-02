package trade

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/tx"
)

// Тести FR-TR-01–07: пропозиція, прийняття/відхилення/скасування/автозакриття, резервування,
// атомарний обмін, Idempotency-Key, перевірки в транзакції, історія.

var catalog = map[string]bool{"apple": true, "fish": true, "soap": true, "ball": true}

// fakeInventory — інвентарі гравців з тими самими правилами, що й адаптер tradeInventory над pets.
type fakeInventory struct {
	mu      sync.Mutex
	items   map[string]map[string]int
	locked  [][]string
	failErr error // імітує збій сховища
}

func (f *fakeInventory) validate(items map[string]int) error {
	for id, n := range items {
		if !catalog[id] || n <= 0 {
			return fmt.Errorf("%w: %q", ErrUnknownItem, id)
		}
	}
	return nil
}

func (f *fakeInventory) has(owner string, items map[string]int) error {
	for id, n := range items {
		if f.items[owner][id] < n {
			return fmt.Errorf("%w: %s lacks %s", ErrItemsUnavailable, owner, id)
		}
	}
	return nil
}

func (f *fakeInventory) move(owner string, items map[string]int, sign int) {
	if f.items[owner] == nil {
		f.items[owner] = map[string]int{}
	}
	for id, n := range items {
		f.items[owner][id] += sign * n
		if f.items[owner][id] == 0 {
			delete(f.items[owner], id)
		}
	}
}

func (f *fakeInventory) LockInventories(_ context.Context, owners []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.locked = append(f.locked, slices.Clone(owners))
	return f.failErr
}

func (f *fakeInventory) CheckItems(_ context.Context, owner string, items map[string]int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.validate(items); err != nil {
		return err
	}
	return f.has(owner, items)
}

func (f *fakeInventory) ReserveItems(_ context.Context, owner string, items map[string]int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.validate(items); err != nil {
		return err
	}
	if err := f.has(owner, items); err != nil {
		return err
	}
	f.move(owner, items, -1)
	return nil
}

func (f *fakeInventory) ReleaseItems(_ context.Context, owner string, items map[string]int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.move(owner, items, +1)
	return nil
}

func (f *fakeInventory) ExchangeItems(_ context.Context, from, to string, give, want map[string]int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.has(from, give); err != nil {
		return err
	}
	if err := f.has(to, want); err != nil {
		return err
	}
	f.move(from, give, -1)
	f.move(to, want, -1)
	f.move(to, give, +1)
	f.move(from, want, +1)
	return nil
}

func (f *fakeInventory) of(owner string) map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.items[owner])
}

type fakeFriends struct {
	mu    sync.Mutex
	pairs map[[2]string]bool
	err   error
}

func (f *fakeFriends) set(a, b string, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pairs[[2]string{a, b}], f.pairs[[2]string{b, a}] = ok, ok
}

func (f *fakeFriends) AreFriends(_ context.Context, a, b string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pairs[[2]string{a, b}], f.err
}

type event struct {
	user   string
	status Status
}

type recorder struct {
	mu      sync.Mutex
	events  []event
	expires map[string]time.Time
}

func (r *recorder) TradeChanged(_ context.Context, user string, o *Offer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event{user, o.Status})
}

func (r *recorder) ScheduleTradeExpiry(_ context.Context, offerID string, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expires[offerID] = at
}

const (
	alice = "alice"
	bob   = "bob"
	carol = "carol"
)

type fixture struct {
	svc     *Service
	clk     *clock.Manual
	inv     *fakeInventory
	friends *fakeFriends
	rec     *recorder
	offers  *MemoryOfferRepository
	ctx     context.Context
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		clk: clock.NewManual(t0),
		inv: &fakeInventory{items: map[string]map[string]int{
			alice: {"apple": 5, "soap": 1},
			bob:   {"fish": 3},
			carol: {"ball": 1},
		}},
		friends: &fakeFriends{pairs: map[[2]string]bool{}},
		rec:     &recorder{expires: map[string]time.Time{}},
		offers:  NewMemoryOfferRepository(),
		ctx:     context.Background(),
	}
	f.friends.set(alice, bob, true)
	f.svc = NewService(Deps{
		Offers:      f.offers,
		Idempotency: NewMemoryIdempotencyStore(),
		Inventory:   f.inv,
		Friends:     f.friends,
		Notifier:    f.rec,
		Expiry:      f.rec,
		Tx:          &tx.Local{},
		Clock:       f.clk,
	})
	return f
}

// offer — стандартна пропозиція: Аліса віддає 2 яблука за 1 рибу Боба.
func (f *fixture) offer(t *testing.T) *Offer {
	t.Helper()
	o, err := f.svc.Create(f.ctx, alice, bob, map[string]int{"apple": 2}, map[string]int{"fish": 1})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return o
}

func (f *fixture) assertItems(t *testing.T, owner string, want map[string]int) {
	t.Helper()
	if got := f.inv.of(owner); !maps.Equal(got, want) {
		t.Errorf("%s has %v, want %v", owner, got, want)
	}
}

func (f *fixture) stored(t *testing.T, id string) *Offer {
	t.Helper()
	o, err := f.offers.ByIDForUpdate(f.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// --- FR-TR-01: пропозиція обміну ---

func TestCreate_ReservesGivenItems(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)

	if o.Status != StatusPending || o.FromUser != alice || o.ToUser != bob {
		t.Fatalf("offer = %+v", o)
	}
	// FR-TR-03: віддані предмети резервуються, тобто зникають з інвентаря ініціатора.
	f.assertItems(t, alice, map[string]int{"apple": 3, "soap": 1})
	f.assertItems(t, bob, map[string]int{"fish": 3})
	if at := f.rec.expires[o.ID]; !at.Equal(t0.Add(OfferTTL)) {
		t.Errorf("expiry scheduled at %v, want %v", at, t0.Add(OfferTTL))
	}
	if len(f.rec.events) != 1 || f.rec.events[0] != (event{bob, StatusPending}) {
		t.Errorf("events = %v, want recipient notified", f.rec.events)
	}
}

func TestCreate_RequestDoesNotReserve(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Create(f.ctx, alice, bob, nil, map[string]int{"fish": 1}); err != nil {
		t.Fatal(err)
	}
	f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
}

func TestCreate_Rejected(t *testing.T) {
	tests := []struct {
		name       string
		from, to   string
		give, want map[string]int
		wantErr    error
	}{
		{"not friends (403)", alice, carol, map[string]int{"apple": 1}, nil, ErrNotFriends},
		{"initiator lacks items", alice, bob, map[string]int{"apple": 6}, nil, ErrItemsUnavailable},
		{"recipient lacks items", alice, bob, nil, map[string]int{"fish": 4}, ErrItemsUnavailable},
		{"unknown item", alice, bob, map[string]int{"sword": 1}, nil, ErrUnknownItem},
		{"trade with yourself", alice, alice, map[string]int{"apple": 1}, nil, apperr.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.svc.Create(f.ctx, tt.from, tt.to, tt.give, tt.want)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
			if offers, _ := f.offers.ListByUser(f.ctx, alice); len(offers) != 0 {
				t.Error("rejected offer must not be stored")
			}
			if len(f.rec.events) != 0 {
				t.Error("rejected offer must not notify anyone")
			}
		})
	}
	if !errors.Is(ErrNotFriends, apperr.ErrForbidden) {
		t.Error("ErrNotFriends must map to 403")
	}
}

// --- FR-TR-02, FR-TR-04: прийняття й атомарний обмін ---

func TestAccept_ExchangesItems(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	f.clk.Advance(time.Hour)

	got, err := f.svc.Accept(f.ctx, bob, o.ID, "")
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if got.Status != StatusCompleted || !got.ClosedAt.Equal(t0.Add(time.Hour)) {
		t.Errorf("offer = %+v, want completed", got)
	}
	f.assertItems(t, alice, map[string]int{"apple": 3, "soap": 1, "fish": 1})
	f.assertItems(t, bob, map[string]int{"fish": 2, "apple": 2})
	if f.stored(t, o.ID).Status != StatusCompleted {
		t.Error("completed status must be saved")
	}
	// Обидва інвентарі блокуються перед обміном.
	if len(f.inv.locked) != 1 || !slices.Equal(f.inv.locked[0], []string{alice, bob}) {
		t.Errorf("locked = %v, want both players", f.inv.locked)
	}
	if last := f.rec.events[len(f.rec.events)-1]; last != (event{alice, StatusCompleted}) {
		t.Errorf("last event = %v, want initiator told about completion", last)
	}
}

func TestAccept_OnlyRecipient(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)

	if _, err := f.svc.Accept(f.ctx, alice, o.ID, ""); !errors.Is(err, ErrNotRecipient) || !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("initiator accepting: err = %v, want ErrNotRecipient", err)
	}
	// Сторонній гравець навіть не бачить пропозиції.
	if _, err := f.svc.Accept(f.ctx, carol, o.ID, ""); !errors.Is(err, ErrOfferNotFound) {
		t.Errorf("outsider accepting: err = %v, want ErrOfferNotFound", err)
	}
	if _, err := f.svc.Accept(f.ctx, bob, "missing", ""); !errors.Is(err, ErrOfferNotFound) || !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown offer: err = %v, want ErrOfferNotFound", err)
	}
	if f.stored(t, o.ID).Status != StatusPending {
		t.Error("rejected attempts must leave the offer pending")
	}
	f.assertItems(t, alice, map[string]int{"apple": 3, "soap": 1})
}

func TestAccept_Twice(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	if _, err := f.svc.Accept(f.ctx, bob, o.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Accept(f.ctx, bob, o.ID, ""); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("second accept: err = %v, want ErrInvalidTransition (409)", err)
	}
	// Предмети перемістилися лише один раз.
	f.assertItems(t, bob, map[string]int{"fish": 2, "apple": 2})
}

func TestAccept_ConcurrentHasOneWinner(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)

	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.svc.Accept(f.ctx, bob, o.ID, ""); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d concurrent accepts succeeded, want exactly 1", wins)
	}
	f.assertItems(t, alice, map[string]int{"apple": 3, "soap": 1, "fish": 1})
	f.assertItems(t, bob, map[string]int{"fish": 2, "apple": 2})
}

// --- FR-TR-06: перевірки в транзакції ---

func TestAccept_FailsWhenNoLongerFriends(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	f.friends.set(alice, bob, false)

	got, err := f.svc.Accept(f.ctx, bob, o.ID, "")
	var failed *FailedError
	if !errors.As(err, &failed) || failed.Reason != ReasonNotFriends || !errors.Is(err, apperr.ErrUnprocessable) {
		t.Fatalf("err = %v, want FailedError not_friends (422)", err)
	}
	if got == nil || got.Status != StatusFailed || got.FailReason != ReasonNotFriends {
		t.Fatalf("offer = %+v, want failed with reason", got)
	}
	// Невдача — не відкат: статус failed збережено, резерв повернуто, предмети не переміщено.
	if f.stored(t, o.ID).Status != StatusFailed {
		t.Error("failed status must be saved")
	}
	f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
	f.assertItems(t, bob, map[string]int{"fish": 3})
}

func TestAccept_FailsWhenRecipientLostItems(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	f.inv.items[bob] = map[string]int{} // риба зникла (наприклад, віддана в іншому обміні)

	_, err := f.svc.Accept(f.ctx, bob, o.ID, "")
	var failed *FailedError
	if !errors.As(err, &failed) || failed.Reason != ReasonItemsUnavailable {
		t.Fatalf("err = %v, want FailedError items_unavailable", err)
	}
	f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
	if f.rec.events[len(f.rec.events)-1] != (event{alice, StatusFailed}) {
		t.Error("initiator must be told the trade failed")
	}
}

func TestAccept_InfrastructureErrorRollsBack(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	f.friends.err = errors.New("db down")

	if _, err := f.svc.Accept(f.ctx, bob, o.ID, ""); err == nil || errors.Is(err, apperr.ErrUnprocessable) {
		t.Fatalf("err = %v, want the infrastructure error, not a business failure", err)
	}
	if f.stored(t, o.ID).Status != StatusPending {
		t.Error("offer must stay pending when the check itself failed")
	}
}

// --- FR-TR-02: відхилення, скасування, автозакриття ---

func TestDecline(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)

	if _, err := f.svc.Decline(f.ctx, alice, o.ID); !errors.Is(err, ErrNotRecipient) {
		t.Errorf("initiator declining: err = %v, want ErrNotRecipient", err)
	}
	got, err := f.svc.Decline(f.ctx, bob, o.ID)
	if err != nil || got.Status != StatusDeclined {
		t.Fatalf("Decline = %+v, %v", got, err)
	}
	f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
	if _, err := f.svc.Cancel(f.ctx, alice, o.ID); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("cancel after decline: err = %v, want ErrInvalidTransition", err)
	}
}

func TestCancel(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)

	if _, err := f.svc.Cancel(f.ctx, bob, o.ID); !errors.Is(err, ErrNotInitiator) || !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("recipient cancelling: err = %v, want ErrNotInitiator", err)
	}
	got, err := f.svc.Cancel(f.ctx, alice, o.ID)
	if err != nil || got.Status != StatusCancelled {
		t.Fatalf("Cancel = %+v, %v", got, err)
	}
	f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
	if f.rec.events[len(f.rec.events)-1] != (event{bob, StatusCancelled}) {
		t.Error("recipient must be told about the cancellation")
	}
	if _, err := f.svc.Accept(f.ctx, bob, o.ID, ""); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("accept after cancel: err = %v, want ErrInvalidTransition", err)
	}
}

func TestAnswerAfterExpiry(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	f.clk.Advance(OfferTTL)

	got, err := f.svc.Accept(f.ctx, bob, o.ID, "")
	if !errors.Is(err, ErrOfferExpired) || !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("accept after 24h: err = %v, want ErrOfferExpired (409)", err)
	}
	if got == nil || got.Status != StatusExpired {
		t.Fatalf("offer = %+v, want expired", got)
	}
	// Прострочення закривається тут же: резерв повертається, обидва гравці дізнаються.
	if f.stored(t, o.ID).Status != StatusExpired {
		t.Error("expired status must be saved")
	}
	f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
	f.assertItems(t, bob, map[string]int{"fish": 3})
	n := len(f.rec.events)
	if n < 2 || f.rec.events[n-2].status != StatusExpired || f.rec.events[n-1].status != StatusExpired {
		t.Errorf("events = %v, want both players notified of expiry", f.rec.events)
	}
}

func TestExpireDue(t *testing.T) {
	f := newFixture(t)
	old := f.offer(t)
	f.clk.Advance(12 * time.Hour)
	fresh := f.offer(t)
	f.clk.Advance(12 * time.Hour) // old — рівно 24 год, fresh — 12 год

	n, err := f.svc.ExpireDue(f.ctx)
	if err != nil || n != 1 {
		t.Fatalf("ExpireDue = %d, %v; want 1", n, err)
	}
	if f.stored(t, old.ID).Status != StatusExpired || f.stored(t, fresh.ID).Status != StatusPending {
		t.Error("only the 24h-old offer must expire")
	}
	f.assertItems(t, alice, map[string]int{"apple": 3, "soap": 1}) // резерв fresh лишився

	if n, _ := f.svc.ExpireDue(f.ctx); n != 0 {
		t.Errorf("second run expired %d offers, want 0", n)
	}
	f.clk.Advance(12 * time.Hour)
	if n, _ := f.svc.ExpireDue(f.ctx); n != 1 {
		t.Errorf("later run expired %d offers, want 1", n)
	}
	f.assertItems(t, alice, map[string]int{"apple": 5, "soap": 1})
}

// --- FR-TR-05: Idempotency-Key ---

func TestAccept_SameKeyTwiceExchangesOnce(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)

	first, err := f.svc.Accept(f.ctx, bob, o.ID, "key-1")
	if err != nil {
		t.Fatal(err)
	}
	// Подвійний клік або мережевий повтор: той самий результат без повторного обміну.
	second, err := f.svc.Accept(f.ctx, bob, o.ID, "key-1")
	if err != nil {
		t.Fatalf("repeat with the same key: %v", err)
	}
	if second.ID != first.ID || second.Status != StatusCompleted {
		t.Errorf("repeat returned %+v, want the completed offer", second)
	}
	f.assertItems(t, bob, map[string]int{"fish": 2, "apple": 2})
	f.assertItems(t, alice, map[string]int{"apple": 3, "soap": 1, "fish": 1})
}

func TestAccept_KeyReusedForAnotherOffer(t *testing.T) {
	f := newFixture(t)
	first := f.offer(t)
	second := f.offer(t)
	if _, err := f.svc.Accept(f.ctx, bob, first.ID, "key-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Accept(f.ctx, bob, second.ID, "key-1"); !errors.Is(err, ErrKeyReused) || !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("same key for another offer: err = %v, want ErrKeyReused (409)", err)
	}
	if f.stored(t, second.ID).Status != StatusPending {
		t.Error("second offer must not be touched")
	}
}

func TestAccept_KeyIsReleasedWhenAttemptErrors(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	f.friends.err = errors.New("db down")
	if _, err := f.svc.Accept(f.ctx, bob, o.ID, "key-1"); err == nil {
		t.Fatal("first attempt should fail")
	}
	// Транзакція відкотилася разом із ключем, тож повтор виконується заново.
	f.friends.err = nil
	got, err := f.svc.Accept(f.ctx, bob, o.ID, "key-1")
	if err != nil || got.Status != StatusCompleted {
		t.Fatalf("retry with the same key = %+v, %v; want completed", got, err)
	}
}

func TestAccept_KeyAfterBusinessFailureReturnsFailedOffer(t *testing.T) {
	f := newFixture(t)
	o := f.offer(t)
	f.friends.set(alice, bob, false)

	_, err := f.svc.Accept(f.ctx, bob, o.ID, "key-1")
	if !errors.Is(err, apperr.ErrUnprocessable) {
		t.Fatalf("first attempt: err = %v, want 422", err)
	}
	// Як описано в README (FR-TR-06): повтор із тим самим ключем повертає цю ж пропозицію зі статусом failed.
	f.friends.set(alice, bob, true)
	got, err := f.svc.Accept(f.ctx, bob, o.ID, "key-1")
	if err != nil || got.Status != StatusFailed {
		t.Fatalf("repeat = %+v, %v; want stored failed offer", got, err)
	}
}

func TestAccept_KeysBelongToTheUser(t *testing.T) {
	f := newFixture(t)
	f.friends.set(carol, bob, true)
	fromAlice := f.offer(t)
	fromCarol, err := f.svc.Create(f.ctx, carol, bob, map[string]int{"ball": 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Accept(f.ctx, bob, fromAlice.ID, "k"); err != nil {
		t.Fatal(err)
	}
	// Інший гравець може використати таке саме значення ключа для своєї пропозиції.
	f.friends.set(carol, alice, true)
	toAlice, _ := f.svc.Create(f.ctx, carol, alice, nil, map[string]int{"soap": 1})
	if _, err := f.svc.Accept(f.ctx, alice, toAlice.ID, "k"); err != nil {
		t.Errorf("alice using the same key value: %v", err)
	}
	if f.stored(t, fromCarol.ID).Status != StatusPending {
		t.Error("unrelated offer changed")
	}
}

// --- FR-TR-07: активні пропозиції й історія ---

func TestActiveAndHistory(t *testing.T) {
	f := newFixture(t)
	f.inv.items[alice]["apple"] = 6 // три пропозиції по 2 яблука в резерві одночасно
	accepted := f.offer(t)
	f.clk.Advance(time.Minute)
	declined := f.offer(t)
	f.clk.Advance(time.Minute)
	pending := f.offer(t)
	_, _ = f.svc.Accept(f.ctx, bob, accepted.ID, "")
	_, _ = f.svc.Decline(f.ctx, bob, declined.ID)

	active, err := f.svc.Active(f.ctx, bob)
	if err != nil || len(active) != 1 || active[0].ID != pending.ID {
		t.Fatalf("Active = %v, %v; want only the pending offer", ids(active), err)
	}
	history, err := f.svc.History(f.ctx, alice)
	if err != nil || !slices.Equal(ids(history), []string{declined.ID, accepted.ID}) {
		t.Fatalf("History = %v, %v; want closed offers, newest first", ids(history), err)
	}
	if h, _ := f.svc.History(f.ctx, carol); len(h) != 0 {
		t.Errorf("carol's history = %v, want empty", ids(h))
	}

	// Прострочена, але ще не закрита воркером пропозиція вже не активна.
	f.clk.Advance(OfferTTL)
	if a, _ := f.svc.Active(f.ctx, bob); len(a) != 0 {
		t.Errorf("Active after 24h = %v, want empty", ids(a))
	}
}

func TestHistory_IsLimited(t *testing.T) {
	f := newFixture(t)
	f.inv.items[alice]["apple"] = HistoryLimit + 10
	for range HistoryLimit + 5 {
		o, err := f.svc.Create(f.ctx, alice, bob, map[string]int{"apple": 1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.svc.Cancel(f.ctx, alice, o.ID)
		f.clk.Advance(time.Second)
	}
	if h, _ := f.svc.History(f.ctx, alice); len(h) != HistoryLimit {
		t.Errorf("history has %d offers, want %d", len(h), HistoryLimit)
	}
}

func TestService_WithoutOptionalPorts(t *testing.T) {
	inv := &fakeInventory{items: map[string]map[string]int{alice: {"apple": 1}}}
	friends := &fakeFriends{pairs: map[[2]string]bool{{alice, bob}: true, {bob, alice}: true}}
	svc := NewService(Deps{Offers: NewMemoryOfferRepository(), Inventory: inv, Friends: friends, Tx: &tx.Local{}, Clock: clock.NewManual(t0)})
	ctx := context.Background()
	o, err := svc.Create(ctx, alice, bob, map[string]int{"apple": 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Без сховища ключів Idempotency-Key ігнорується, обмін усе одно працює.
	if got, err := svc.Accept(ctx, bob, o.ID, "key"); err != nil || got.Status != StatusCompleted {
		t.Fatalf("Accept without notifier and idempotency store = %+v, %v", got, err)
	}
}

func ids(offers []*Offer) []string {
	out := make([]string, len(offers))
	for i, o := range offers {
		out[i] = o.ID
	}
	return out
}
