package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// refreshWindow повторює вікно перечитування рейтингу у фронтенді (web/src/features/leaderboard/live.ts):
// після події панель перечитується одразу, якщо з попереднього перечитування минуло ≥ 3 с,
// інакше — у кінці вікна. Так інструмент вимірює те, що гравець справді бачить на екрані.
const refreshWindow = 3 * time.Second

type scoreChanged struct {
	UserID string `json:"userId"`
	Score  int    `json:"score"`
}

type friendsBoard struct {
	Entries []struct {
		Score  int `json:"score"`
		Player struct {
			ID string `json:"id"`
		} `json:"player"`
	} `json:"entries"`
}

func (b friendsBoard) score(id string) (int, bool) {
	for _, e := range b.Entries {
		if e.Player.ID == id {
			return e.Score, true
		}
	}
	return 0, false
}

// runLeaderboard: спостерігач дружить з власниками, підписаний на канал leaderboard і тримає відкритою
// панель «Рейтинг друзів». Вимір — від надсилання дії власника до моменту, коли панель спостерігача
// показує новий рахунок цього власника.
func runLeaderboard(ctx context.Context, o options) ([]sample, error) {
	run := runID()
	observer := newPlayer(o.base, o.origin, "lbo"+run, o.insecure)
	if err := observer.signUp("secret123"); err != nil {
		return nil, fmt.Errorf("observer: %w", err)
	}
	owners, _, err := makeOwners(o, run, (o.samples+len(actions)-1)/len(actions))
	if err != nil {
		return nil, err
	}
	for _, ow := range owners {
		if err := ow.befriend(observer); err != nil {
			return nil, fmt.Errorf("befriend: %w", err)
		}
	}
	ws, err := observer.openStream(ctx)
	if err != nil {
		return nil, err
	}
	defer ws.close()
	if err := ws.subscribe(ctx, "leaderboard"); err != nil {
		return nil, err
	}

	var (
		out         []sample
		lastRefresh time.Time
	)
	for _, action := range actions {
		for _, ow := range owners {
			if len(out) == o.samples {
				return out, nil
			}
			start := time.Now()
			if _, err := ow.do("POST", "/pets/me/actions", map[string]string{"action": action}, nil); err != nil {
				return out, err
			}
			answered := time.Since(start)
			var change scoreChanged
			e, err := ws.next(10*time.Second, func(e event) bool {
				return e.Type == "leaderboard.updated" && json.Unmarshal(e.Data, &change) == nil && change.UserID == ow.id
			})
			if err != nil {
				return out, fmt.Errorf("%s %s: %w", ow.nickname, action, err)
			}
			// Вікно перечитування, як у фронтенді.
			if wait := time.Until(lastRefresh.Add(refreshWindow)); wait > 0 {
				time.Sleep(wait)
			}
			if err := waitBoard(observer, ow.id, change.Score); err != nil {
				return out, err
			}
			lastRefresh = time.Now()
			out = append(out, sample{request: answered, event: e.At.Sub(start), visible: time.Since(start)})
			time.Sleep(o.gap)
		}
	}
	return out, nil
}

// waitBoard перечитує рейтинг друзів, доки там не з'явиться новий рахунок гравця.
func waitBoard(observer *player, id string, score int) error {
	deadline := time.Now().Add(10 * time.Second)
	for {
		var b friendsBoard
		if _, err := observer.do("GET", "/leaderboard/friends", nil, &b); err != nil {
			return err
		}
		if got, ok := b.score(id); ok && got >= score {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("friends leaderboard still has no score %d for %s", score, id)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
