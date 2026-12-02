package trade

import (
	"context"
	"fmt"
	"time"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/id"
	"github.com/voloshmiak/tamagochi/internal/platform/tx"
)

var ErrNotFriends = fmt.Errorf("%w: you can only trade with friends", apperr.ErrForbidden)

type OfferRepository interface {
	Create(ctx context.Context, o *Offer) error
	ByIDForUpdate(ctx context.Context, id string) (*Offer, error)
	Save(ctx context.Context, o *Offer) error
	ListByUser(ctx context.Context, user string) ([]*Offer, error)
	ListPendingExpired(ctx context.Context, now time.Time) ([]string, error)
}

type IdempotencyStore interface {
	Get(ctx context.Context, key string) (*Offer, bool, error)
	Put(ctx context.Context, key string, result *Offer) error
}

type InventoryPort interface {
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

type Service struct {
	offers   OfferRepository
	idem     IdempotencyStore
	inv      InventoryPort
	friends  FriendChecker
	notifier Notifier
	tx       tx.Manager
	clock    clock.Clock
}

func NewService(offers OfferRepository, idem IdempotencyStore, inv InventoryPort, friends FriendChecker,
	n Notifier, t tx.Manager, c clock.Clock) *Service {
	return &Service{offers: offers, idem: idem, inv: inv, friends: friends, notifier: n, tx: t, clock: c}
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
		if err := s.inv.CheckItems(ctx, from, o.Give); err != nil {
			return err
		}
		if err := s.inv.CheckItems(ctx, to, o.Want); err != nil {
			return err
		}
		if err := s.offers.Create(ctx, o); err != nil {
			return err
		}
		s.notify(ctx, o.ToUser, o)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return o, nil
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

func (s *Service) Accept(ctx context.Context, user, offerID, idemKey string) (*Offer, error) {
	return nil, apperr.ErrNotImplemented
}

func (s *Service) Decline(ctx context.Context, user, offerID string) (*Offer, error) {
	return nil, apperr.ErrNotImplemented
}

func (s *Service) Cancel(ctx context.Context, user, offerID string) (*Offer, error) {
	return nil, apperr.ErrNotImplemented
}

func (s *Service) ExpireDue(ctx context.Context) (int, error) {
	return 0, apperr.ErrNotImplemented
}

func (s *Service) History(ctx context.Context, user string) ([]*Offer, error) {
	return nil, apperr.ErrNotImplemented
}
