package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/voloshmiak/tamagochi/internal/auth"
	"github.com/voloshmiak/tamagochi/internal/engine"
	"github.com/voloshmiak/tamagochi/internal/pets"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/trade"
)

func newTradeService(st storage, petSvc *pets.Service, friends trade.FriendChecker, n engine.Notifier, c clock.Clock) *trade.Service {
	return trade.NewService(trade.Deps{
		Offers:      st.offers,
		Idempotency: st.tradeKeys,
		Inventory:   tradeInventory{pets: petSvc},
		Friends:     friends,
		Notifier:    n,
		Expiry:      n,
		Tx:          st.tx,
		Clock:       c,
	})
}

type tradeInventory struct {
	pets *pets.Service
}

var _ trade.InventoryPort = tradeInventory{}

func (a tradeInventory) LockInventories(ctx context.Context, owners []string) error {
	return a.pets.LockInventories(ctx, owners)
}

func (a tradeInventory) CheckItems(ctx context.Context, owner string, items map[string]int) error {
	return inventoryErr(a.pets.CheckItems(ctx, owner, items))
}

func (a tradeInventory) ReserveItems(ctx context.Context, owner string, items map[string]int) error {
	return inventoryErr(a.pets.ReserveItems(ctx, owner, items))
}

func (a tradeInventory) ReleaseItems(ctx context.Context, owner string, items map[string]int) error {
	return inventoryErr(a.pets.ReleaseItems(ctx, owner, items))
}

func (a tradeInventory) ExchangeItems(ctx context.Context, from, to string, give, want map[string]int) error {
	return inventoryErr(a.pets.ExchangeItems(ctx, from, to, give, want))
}

func inventoryErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pets.ErrNoItem):
		return fmt.Errorf("%w: %v", trade.ErrItemsUnavailable, err)
	case errors.Is(err, pets.ErrBadItems):
		return fmt.Errorf("%w: %v", trade.ErrUnknownItem, err)
	default:
		return err
	}
}

type tradePlayers struct {
	users auth.UserRepository
}

var _ trade.PlayerNames = tradePlayers{}

func (p tradePlayers) Nickname(ctx context.Context, userID string) (string, error) {
	u, err := p.users.ByID(ctx, userID)
	if errors.Is(err, auth.ErrUserNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return u.Nickname, nil
}
