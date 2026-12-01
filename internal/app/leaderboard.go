package app

import (
	"context"

	"github.com/voloshmiak/tamagochi/internal/auth"
	"github.com/voloshmiak/tamagochi/internal/leaderboard"
)

type leaderboardPlayers struct {
	users auth.UserRepository
}

var _ leaderboard.PlayerDirectory = leaderboardPlayers{}

func (d leaderboardPlayers) Players(ctx context.Context, ids []string) (map[string]leaderboard.Player, error) {
	if len(ids) == 0 {
		return map[string]leaderboard.Player{}, nil
	}
	users, err := d.users.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]leaderboard.Player, len(users))
	for _, u := range users {
		out[u.ID] = leaderboard.Player{ID: u.ID, Nickname: u.Nickname, Avatar: u.Avatar}
	}
	return out, nil
}
