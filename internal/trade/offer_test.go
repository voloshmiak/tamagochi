package trade

import (
	"errors"
	"testing"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func TestNewOffer(t *testing.T) {
	o, err := NewOffer("o1", "alice", "bob", map[string]int{"apple": 2}, map[string]int{"fish": 1}, t0)
	if err != nil {
		t.Fatalf("NewOffer: %v", err)
	}
	if o.Status != StatusPending || !o.CreatedAt.Equal(t0) || !o.ExpiresAt.Equal(t0.Add(24*time.Hour)) {
		t.Errorf("offer = %+v, want pending, expiring in 24h", o)
	}
	// Одностороння пропозиція (подарунок або прохання) дозволена.
	if _, err := NewOffer("o2", "alice", "bob", map[string]int{"apple": 1}, nil, t0); err != nil {
		t.Errorf("gift offer: %v", err)
	}
	if _, err := NewOffer("o3", "alice", "bob", nil, map[string]int{"fish": 1}, t0); err != nil {
		t.Errorf("request offer: %v", err)
	}
}

func TestNewOffer_Invalid(t *testing.T) {
	tests := []struct {
		name       string
		from, to   string
		give, want map[string]int
	}{
		{"trade with yourself", "alice", "alice", map[string]int{"apple": 1}, nil},
		{"empty offer", "alice", "bob", nil, map[string]int{}},
		{"zero quantity given", "alice", "bob", map[string]int{"apple": 0}, nil},
		{"negative quantity wanted", "alice", "bob", nil, map[string]int{"fish": -1}},
	}
	for _, tt := range tests {
		if _, err := NewOffer("o", tt.from, tt.to, tt.give, tt.want, t0); !errors.Is(err, apperr.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", tt.name, err)
		}
	}
}

func TestOffer_CopiesItems(t *testing.T) {
	give := map[string]int{"apple": 2}
	o, _ := NewOffer("o1", "alice", "bob", give, nil, t0)
	give["apple"] = 100
	if o.Give["apple"] != 2 {
		t.Error("offer must not alias the caller's map")
	}
	c := o.Clone()
	c.Give["apple"] = 7
	if o.Give["apple"] != 2 {
		t.Error("Clone must copy item maps")
	}
}

func TestOffer_IsExpired(t *testing.T) {
	o, _ := NewOffer("o1", "alice", "bob", map[string]int{"apple": 1}, nil, t0)
	if o.IsExpired(t0.Add(24*time.Hour - time.Second)) {
		t.Error("offer must be valid until 24h")
	}
	if !o.IsExpired(t0.Add(24 * time.Hour)) {
		t.Error("offer must expire exactly after 24h")
	}
}

func TestOffer_Transitions(t *testing.T) {
	closers := map[Status]func(*Offer, time.Time) error{
		StatusCompleted: (*Offer).Complete,
		StatusDeclined:  (*Offer).Decline,
		StatusCancelled: (*Offer).Cancel,
		StatusExpired:   (*Offer).Expire,
		StatusFailed:    func(o *Offer, now time.Time) error { return o.Fail(ReasonNotFriends, now) },
	}
	for status, closeFn := range closers {
		t.Run(string(status), func(t *testing.T) {
			o, _ := NewOffer("o1", "alice", "bob", map[string]int{"apple": 1}, nil, t0)
			now := t0.Add(time.Hour)
			if err := closeFn(o, now); err != nil {
				t.Fatalf("closing pending offer: %v", err)
			}
			if o.Status != status || !o.ClosedAt.Equal(now) {
				t.Errorf("status = %s, closedAt = %v; want %s at %v", o.Status, o.ClosedAt, status, now)
			}
			// Закриту пропозицію не можна закрити ще раз жодним способом.
			for other, closeAgain := range closers {
				if err := closeAgain(o, now); !errors.Is(err, ErrInvalidTransition) || !errors.Is(err, apperr.ErrConflict) {
					t.Errorf("%s after %s: err = %v, want ErrInvalidTransition", other, status, err)
				}
			}
			if o.Status != status {
				t.Errorf("failed transition changed status to %s", o.Status)
			}
		})
	}
}

func TestOffer_FailKeepsReason(t *testing.T) {
	o, _ := NewOffer("o1", "alice", "bob", map[string]int{"apple": 1}, nil, t0)
	if err := o.Fail(ReasonItemsUnavailable, t0); err != nil {
		t.Fatal(err)
	}
	if o.FailReason != ReasonItemsUnavailable {
		t.Errorf("FailReason = %q", o.FailReason)
	}
}

func TestFailedError(t *testing.T) {
	for _, reason := range []string{ReasonNotFriends, ReasonItemsUnavailable, "other"} {
		err := &FailedError{Reason: reason}
		if !errors.Is(err, apperr.ErrUnprocessable) {
			t.Errorf("%s: must map to 422 Unprocessable", reason)
		}
		if err.Error() == "" {
			t.Errorf("%s: empty message", reason)
		}
	}
}
