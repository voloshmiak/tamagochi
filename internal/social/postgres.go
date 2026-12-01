package social

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/voloshmiak/tamagochi/internal/platform/pg"
	"github.com/voloshmiak/tamagochi/internal/platform/pg/pgdb"
)

type PgRepository struct {
	Pool *pgxpool.Pool
}

func (r PgRepository) Get(ctx context.Context, a, b string) (Relation, bool, error) {
	row, err := pg.Queries(ctx, r.Pool).FriendshipBetween(ctx, pgdb.FriendshipBetweenParams{UserA: a, UserB: b})
	if pg.IsNoRows(err) {
		return Relation{}, false, nil
	}
	if err != nil {
		return Relation{}, false, fmt.Errorf("load friendship: %w", err)
	}
	return Relation{
		From:      row.FromUser,
		To:        row.ToUser,
		Status:    Status(row.Status),
		CreatedAt: row.CreatedAt,
	}, true, nil
}

func (r PgRepository) Create(ctx context.Context, rel Relation) error {
	err := pg.Queries(ctx, r.Pool).CreateFriendship(ctx, pgdb.CreateFriendshipParams{
		FromUser:  rel.From,
		ToUser:    rel.To,
		Status:    string(rel.Status),
		CreatedAt: rel.CreatedAt,
	})
	// два одночасні запити між тими самими гравцями: другий упреться в унікальний індекс пари
	if pg.UniqueViolation(err) != "" {
		return ErrRequestExists
	}
	if err != nil {
		return fmt.Errorf("create friendship: %w", err)
	}
	return nil
}
