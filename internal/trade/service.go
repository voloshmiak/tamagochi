package trade

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/id"
	"github.com/voloshmiak/tamagochi/internal/platform/tx"
)

var (
	ErrNotFriends   = fmt.Errorf("%w: you can only trade with friends", apperr.ErrForbidden)
	ErrNotRecipient = fmt.Errorf("%w: only the recipient can answer the offer", apperr.ErrForbidden)
	ErrNotInitiator = fmt.Errorf("%w: only the initiator can cancel the offer", apperr.ErrForbidden)
	ErrOfferExpired = fmt.Errorf("%w: offer has expired", apperr.ErrConflict)
	ErrKeyReused    = fmt.Errorf("%w: idempotency key was already used for another offer", apperr.ErrConflict)
)

const (
	ReasonNotFriends       = "not_friends"
	ReasonItemsUnavailable = "items_unavailable"
)

type FailedError struct {
	Reason string
}

func (e *FailedError) Error() string {
	switch e.Reason {
	case ReasonNotFriends:
		return "trade failed: players are no longer friends"
	case ReasonItemsUnavailable:
		return "trade failed: the items no longer belong to the players"
	default:
		return "trade failed: " + e.Reason
	}
}

func (e *FailedError) Unwrap() error { return apperr.ErrUnprocessable }

type OfferRepository interface {
	Create(ctx context.Context, o *Offer) error
	ByIDForUpdate(ctx context.Context, id string) (*Offer, error)
	Save(ctx context.Context, o *Offer) error
	ListByUser(ctx context.Context, user string) ([]*Offer, error)
	ListPendingExpired(ctx context.Context, now time.Time) ([]string, error)
}

type IdempotencyStore interface {
	Claim(ctx context.Context, user, key, offerID string, now time.Time) (storedOfferID string, claimed bool, err error)
}

type InventoryPort interface {
	LockInventories(ctx context.Context, owners []string) error
	CheckItems(ctx context.Context, owner string, items map[string]int) error
	ReserveItems(ctx context.Context, owner string, items map[string]int) error
	ReleaseItems(ctx context.Context, owner string, items map[string]int) error
	ExchangeItems(ctx context.Context, from, to string, give, want map[string]int) error
}

type FriendChecker interface {
	AreFriends(ctx context.Context, a, b string) (bool, error)
}

type Notifier interface {
	TradeChanged(ctx context.Context, userID string, o *Offer)
}

type ExpiryScheduler interface {
	ScheduleTradeExpiry(ctx context.Context, offerID string, at time.Time)
}

type Deps struct {
	Offers      OfferRepository
	Idempotency IdempotencyStore
	Inventory   InventoryPort
	Friends     FriendChecker
	Notifier    Notifier
	Expiry      ExpiryScheduler
	Tx          tx.Manager
	Clock       clock.Clock
}

type Service struct {
	offers   OfferRepository
	idem     IdempotencyStore
	inv      InventoryPort
	friends  FriendChecker
	notifier Notifier
	expiry   ExpiryScheduler
	tx       tx.Manager
	clock    clock.Clock
}

func NewService(d Deps) *Service {
	return &Service{
		offers:   d.Offers,
		idem:     d.Idempotency,
		inv:      d.Inventory,
		friends:  d.Friends,
		notifier: d.Notifier,
		expiry:   d.Expiry,
		tx:       d.Tx,
		clock:    d.Clock,
	}
}

func (s *Service) Create(ctx context.Context, from, to string, give, want map[string]int) (*Offer, error) {
	o, err := NewOffer(id.New(), from, to, give, want, s.clock.Now())
	if err != nil {
		return nil, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.requireFriends(ctx, from, to); err != nil {
			return err
		}
		if err := s.inv.CheckItems(ctx, to, o.Want); err != nil {
			return err
		}
		if len(o.Give) > 0 {
			if err := s.inv.ReserveItems(ctx, from, o.Give); err != nil {
				return err
			}
		}
		if err := s.offers.Create(ctx, o); err != nil {
			return err
		}
		if s.expiry != nil {
			s.expiry.ScheduleTradeExpiry(ctx, o.ID, o.ExpiresAt)
		}
		s.notify(ctx, o.ToUser, o)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return o, nil
}

func (s *Service) Accept(ctx context.Context, user, offerID, idemKey string) (*Offer, error) {
	if idemKey == "" || s.idem == nil {
		return s.accept(ctx, user, offerID)
	}
	var out *Offer
	var outcome error
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		stored, claimed, err := s.idem.Claim(ctx, user, idemKey, offerID, s.clock.Now())
		if err != nil {
			return err
		}
		if !claimed {
			if stored != offerID {
				return ErrKeyReused
			}
			out, err = s.offers.ByIDForUpdate(ctx, offerID)
			return err
		}
		out, outcome = s.accept(ctx, user, offerID)
		if out == nil {
			return outcome
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, outcome
}

func (s *Service) accept(ctx context.Context, user, offerID string) (*Offer, error) {
	return s.update(ctx, user, offerID, func(ctx context.Context, o *Offer, now time.Time) error {
		if o.ToUser != user {
			return ErrNotRecipient
		}
		if err := s.inv.LockInventories(ctx, []string{o.FromUser, o.ToUser}); err != nil {
			return err
		}
		if err := s.release(ctx, o); err != nil {
			return err
		}
		reason, err := s.verify(ctx, o)
		if err != nil {
			return err
		}
		if reason == "" {
			err = s.inv.ExchangeItems(ctx, o.FromUser, o.ToUser, o.Give, o.Want)
			if errors.Is(err, ErrItemsUnavailable) {
				reason, err = ReasonItemsUnavailable, nil
			}
			if err != nil {
				return err
			}
		}
		if reason != "" {
			if err := o.Fail(reason, now); err != nil {
				return err
			}
			s.notify(ctx, o.FromUser, o)
			return &FailedError{Reason: reason}
		}
		if err := o.Complete(now); err != nil {
			return err
		}
		s.notify(ctx, o.FromUser, o)
		return nil
	})
}

func (s *Service) Decline(ctx context.Context, user, offerID string) (*Offer, error) {
	return s.update(ctx, user, offerID, func(ctx context.Context, o *Offer, now time.Time) error {
		if o.ToUser != user {
			return ErrNotRecipient
		}
		if err := o.Decline(now); err != nil {
			return err
		}
		if err := s.release(ctx, o); err != nil {
			return err
		}
		s.notify(ctx, o.FromUser, o)
		return nil
	})
}

func (s *Service) Cancel(ctx context.Context, user, offerID string) (*Offer, error) {
	return s.update(ctx, user, offerID, func(ctx context.Context, o *Offer, now time.Time) error {
		if o.FromUser != user {
			return ErrNotInitiator
		}
		if err := o.Cancel(now); err != nil {
			return err
		}
		if err := s.release(ctx, o); err != nil {
			return err
		}
		s.notify(ctx, o.ToUser, o)
		return nil
	})
}

func (s *Service) update(ctx context.Context, user, offerID string,
	apply func(ctx context.Context, o *Offer, now time.Time) error) (*Offer, error) {
	now := s.clock.Now()
	var out *Offer
	var outcome error
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		o, err := s.offers.ByIDForUpdate(ctx, offerID)
		if err != nil {
			return err
		}
		if o.FromUser != user && o.ToUser != user {
			return ErrOfferNotFound
		}
		if o.Status != StatusPending {
			return fmt.Errorf("%w (status %s)", ErrInvalidTransition, o.Status)
		}
		if o.IsExpired(now) {
			if err := s.expire(ctx, o, now); err != nil {
				return err
			}
			out, outcome = o, ErrOfferExpired
			return nil
		}
		if err := apply(ctx, o, now); err != nil {
			if _, failed := errors.AsType[*FailedError](err); !failed {
				return err
			}
			outcome = err
		}
		if err := s.offers.Save(ctx, o); err != nil {
			return err
		}
		out = o
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, outcome
}

func (s *Service) ExpireDue(ctx context.Context) (int, error) {
	now := s.clock.Now()
	ids, err := s.offers.ListPendingExpired(ctx, now)
	if err != nil {
		return 0, err
	}
	expired := 0
	for _, offerID := range ids {
		done := false
		err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
			o, err := s.offers.ByIDForUpdate(ctx, offerID)
			if err != nil {
				return err
			}
			if o.Status != StatusPending || !o.IsExpired(now) {
				return nil
			}
			done = true
			return s.expire(ctx, o, now)
		})
		if err != nil {
			return expired, err
		}
		if done {
			expired++
		}
	}
	return expired, nil
}

func (s *Service) expire(ctx context.Context, o *Offer, now time.Time) error {
	if err := o.Expire(now); err != nil {
		return err
	}
	if err := s.release(ctx, o); err != nil {
		return err
	}
	if err := s.offers.Save(ctx, o); err != nil {
		return err
	}
	s.notify(ctx, o.FromUser, o)
	s.notify(ctx, o.ToUser, o)
	return nil
}

func (s *Service) release(ctx context.Context, o *Offer) error {
	if len(o.Give) == 0 {
		return nil
	}
	return s.inv.ReleaseItems(ctx, o.FromUser, o.Give)
}

func (s *Service) Active(ctx context.Context, user string) ([]*Offer, error) {
	offers, err := s.offers.ListByUser(ctx, user)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	active := make([]*Offer, 0, len(offers))
	for _, o := range offers {
		if o.Status == StatusPending && !o.IsExpired(now) {
			active = append(active, o)
		}
	}
	return active, nil
}

const HistoryLimit = 100

func (s *Service) History(ctx context.Context, user string) ([]*Offer, error) {
	offers, err := s.offers.ListByUser(ctx, user)
	if err != nil {
		return nil, err
	}
	closed := make([]*Offer, 0, min(len(offers), HistoryLimit))
	for _, o := range offers {
		if o.Status == StatusPending {
			continue
		}
		closed = append(closed, o)
		if len(closed) == HistoryLimit {
			break
		}
	}
	return closed, nil
}

func (s *Service) verify(ctx context.Context, o *Offer) (string, error) {
	friends, err := s.friends.AreFriends(ctx, o.FromUser, o.ToUser)
	if err != nil {
		return "", err
	}
	if !friends {
		return ReasonNotFriends, nil
	}
	for owner, items := range map[string]map[string]int{o.FromUser: o.Give, o.ToUser: o.Want} {
		err := s.inv.CheckItems(ctx, owner, items)
		if errors.Is(err, ErrItemsUnavailable) {
			return ReasonItemsUnavailable, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", nil
}

func (s *Service) requireFriends(ctx context.Context, a, b string) error {
	ok, err := s.friends.AreFriends(ctx, a, b)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFriends
	}
	return nil
}

func (s *Service) notify(ctx context.Context, userID string, o *Offer) {
	if s.notifier != nil {
		s.notifier.TradeChanged(ctx, userID, o.Clone())
	}
}
