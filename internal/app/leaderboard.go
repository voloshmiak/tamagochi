package app

import (
	"context"

	"github.com/voloshmiak/tamagochi/internal/auth"
	"github.com/voloshmiak/tamagochi/internal/leaderboard"
	"github.com/voloshmiak/tamagochi/internal/realtime"
)

type leaderboardPlayers struct {
	users auth.UserRepository
}

var _ leaderboard.PlayerDirectory = leaderboardPlayers{}

type leaderboardPublisher struct {
	broker realtime.Broker
}

var _ leaderboard.Publisher = leaderboardPublisher{}

type scoreChanged struct {
	UserID string `json:"userId"`
	Score  int    `json:"score"`
}

func (p leaderboardPublisher) ScoreChanged(ctx context.Context, userID string, score int) {
	realtime.PublishJSON(ctx, p.broker, realtime.LeaderboardTopic, realtime.Message{
		Type: realtime.TypeLeaderboardUpdated,
		Data: scoreChanged{UserID: userID, Score: score},
	})
}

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
