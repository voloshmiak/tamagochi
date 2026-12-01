package social

import (
	"context"
	"fmt"
	"time"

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

func (r PgRepository) Incoming(ctx context.Context, user string) ([]Relation, error) {
	rows, err := pg.Queries(ctx, r.Pool).IncomingFriendRequests(ctx, user)
	if err != nil {
		return nil, fmt.Errorf("load friend requests: %w", err)
	}
	out := make([]Relation, len(rows))
	for i, row := range rows {
		out[i] = Relation{From: row.FromUser, To: row.ToUser, Status: Status(row.Status), CreatedAt: row.CreatedAt}
	}
	return out, nil
}

func (r PgRepository) AcceptRequest(ctx context.Context, from, to string) (bool, error) {
	n, err := pg.Queries(ctx, r.Pool).AcceptFriendRequest(ctx, pgdb.AcceptFriendRequestParams{FromUser: from, ToUser: to})
	if err != nil {
		return false, fmt.Errorf("accept friend request: %w", err)
	}
	return n > 0, nil
}

func (r PgRepository) DeleteRequest(ctx context.Context, from, to string) (bool, error) {
	n, err := pg.Queries(ctx, r.Pool).DeleteFriendRequest(ctx, pgdb.DeleteFriendRequestParams{FromUser: from, ToUser: to})
	if err != nil {
		return false, fmt.Errorf("delete friend request: %w", err)
	}
	return n > 0, nil
}

func (r PgRepository) FriendIDs(ctx context.Context, user string) ([]string, error) {
	ids, err := pg.Queries(ctx, r.Pool).FriendIDs(ctx, user)
	if err != nil {
		return nil, fmt.Errorf("load friends: %w", err)
	}
	return ids, nil
}

func (r PgRepository) Block(ctx context.Context, blocker, blocked string, at time.Time) error {
	err := pg.Queries(ctx, r.Pool).BlockPlayer(ctx, pgdb.BlockPlayerParams{Blocker: blocker, Blocked: blocked, CreatedAt: at})
	if err != nil {
		return fmt.Errorf("block player: %w", err)
	}
	return nil
}

func (r PgRepository) Unblock(ctx context.Context, blocker, blocked string) (bool, error) {
	n, err := pg.Queries(ctx, r.Pool).UnblockPlayer(ctx, pgdb.UnblockPlayerParams{Blocker: blocker, Blocked: blocked})
	if err != nil {
		return false, fmt.Errorf("unblock player: %w", err)
	}
	return n > 0, nil
}

func (r PgRepository) BlockedIDs(ctx context.Context, blocker string) ([]string, error) {
	ids, err := pg.Queries(ctx, r.Pool).BlockedIDs(ctx, blocker)
	if err != nil {
		return nil, fmt.Errorf("load blocked players: %w", err)
	}
	return ids, nil
}
