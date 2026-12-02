package trade

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voloshmiak/tamagochi/internal/platform/pg"
	"github.com/voloshmiak/tamagochi/internal/platform/pg/pgdb"
)

type PgOfferRepository struct {
	Pool *pgxpool.Pool
}

var _ OfferRepository = PgOfferRepository{}

func (r PgOfferRepository) Create(ctx context.Context, o *Offer) error {
	give, want, err := encodeItems(o)
	if err != nil {
		return err
	}
	err = pg.Queries(ctx, r.Pool).CreateTradeOffer(ctx, pgdb.CreateTradeOfferParams{
		ID:         o.ID,
		FromUser:   o.FromUser,
		ToUser:     o.ToUser,
		Give:       give,
		Want:       want,
		Status:     string(o.Status),
		FailReason: o.FailReason,
		CreatedAt:  o.CreatedAt,
		ExpiresAt:  o.ExpiresAt,
		ClosedAt:   closedAt(o),
	})
	if err != nil {
		return fmt.Errorf("create trade offer: %w", err)
	}
	return nil
}

func (r PgOfferRepository) ByIDForUpdate(ctx context.Context, id string) (*Offer, error) {
	row, err := pg.Queries(ctx, r.Pool).TradeOfferByIDForUpdate(ctx, id)
	if pg.IsNoRows(err) {
		return nil, ErrOfferNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock trade offer: %w", err)
	}
	return offerFromRow(row)
}

func (r PgOfferRepository) Save(ctx context.Context, o *Offer) error {
	n, err := pg.Queries(ctx, r.Pool).UpdateTradeOffer(ctx, pgdb.UpdateTradeOfferParams{
		ID:         o.ID,
		Status:     string(o.Status),
		FailReason: o.FailReason,
		ClosedAt:   closedAt(o),
	})
	if err != nil {
		return fmt.Errorf("save trade offer: %w", err)
	}
	if n == 0 {
		return ErrOfferNotFound
	}
	return nil
}

func (r PgOfferRepository) ListByUser(ctx context.Context, user string) ([]*Offer, error) {
	rows, err := pg.Queries(ctx, r.Pool).TradeOffersByUser(ctx, user)
	if err != nil {
		return nil, fmt.Errorf("list trade offers: %w", err)
	}
	offers := make([]*Offer, 0, len(rows))
	for _, row := range rows {
		o, err := offerFromRow(row)
		if err != nil {
			return nil, err
		}
		offers = append(offers, o)
	}
	return offers, nil
}

func (r PgOfferRepository) ListPendingExpired(ctx context.Context, now time.Time) ([]string, error) {
	ids, err := pg.Queries(ctx, r.Pool).PendingExpiredTradeOffers(ctx, now)
	if err != nil {
		return nil, fmt.Errorf("list expired trade offers: %w", err)
	}
	return ids, nil
}

func encodeItems(o *Offer) ([]byte, []byte, error) {
	give, err := json.Marshal(nonNil(o.Give))
	if err != nil {
		return nil, nil, err
	}
	want, err := json.Marshal(nonNil(o.Want))
	if err != nil {
		return nil, nil, err
	}
	return give, want, nil
}

func nonNil(items map[string]int) map[string]int {
	if items == nil {
		return map[string]int{}
	}
	return items
}

func closedAt(o *Offer) *time.Time {
	if o.ClosedAt.IsZero() {
		return nil
	}
	t := o.ClosedAt
	return &t
}

func offerFromRow(row pgdb.TradeOffer) (*Offer, error) {
	o := &Offer{
		ID:         row.ID,
		FromUser:   row.FromUser,
		ToUser:     row.ToUser,
		Give:       map[string]int{},
		Want:       map[string]int{},
		Status:     Status(row.Status),
		FailReason: row.FailReason,
		CreatedAt:  row.CreatedAt,
		ExpiresAt:  row.ExpiresAt,
	}
	if row.ClosedAt != nil {
		o.ClosedAt = *row.ClosedAt
	}
	if err := json.Unmarshal(row.Give, &o.Give); err != nil {
		return nil, fmt.Errorf("decode items of trade offer %s: %w", row.ID, err)
	}
	if err := json.Unmarshal(row.Want, &o.Want); err != nil {
		return nil, fmt.Errorf("decode items of trade offer %s: %w", row.ID, err)
	}
	return o, nil
}
