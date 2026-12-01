package leaderboard

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

const TopN = 100

type Player struct {
	ID       string
	Nickname string
	Avatar   string
}

type Score struct {
	UserID string
	Points int
	Rank   int
}

type Entry struct {
	Player Player
	Points int
	Rank   int
}

type Board struct {
	Top []Entry
	Me  *Entry
}

type Store interface {
	Add(ctx context.Context, userID string, points int) (int, error)
	Top(ctx context.Context, n int) ([]Score, error)
	Position(ctx context.Context, userID string) (Score, bool, error)
	Remove(ctx context.Context, userIDs ...string) error
	Scores(ctx context.Context, userIDs []string) (map[string]int, error)
}

type PlayerDirectory interface {
	Players(ctx context.Context, ids []string) (map[string]Player, error)
}

type FriendLister interface {
	FriendIDs(ctx context.Context, user string) ([]string, error)
}

type Publisher interface {
	ScoreChanged(ctx context.Context, userID string, score int)
}

type Deps struct {
	Store     Store
	Players   PlayerDirectory
	Friends   FriendLister
	Publisher Publisher
}

type Service struct {
	store     Store
	players   PlayerDirectory
	friends   FriendLister
	publisher Publisher
}

func NewService(d Deps) *Service {
	return &Service{store: d.Store, players: d.Players, friends: d.Friends, publisher: d.Publisher}
}

func (s *Service) AddPoints(ctx context.Context, userID string, points int) error {
	if points <= 0 {
		return nil
	}
	score, err := s.store.Add(ctx, userID, points)
	if err != nil {
		return fmt.Errorf("add points: %w", err)
	}
	if s.publisher != nil {
		s.publisher.ScoreChanged(ctx, userID, score)
	}
	return nil
}

func (s *Service) Global(ctx context.Context, user string) (Board, error) {
	top, err := s.top(ctx)
	if err != nil {
		return Board{}, err
	}
	board := Board{Top: top}
	for i := range top {
		if top[i].Player.ID == user {
			me := top[i]
			board.Me = &me
			return board, nil
		}
	}
	me, err := s.position(ctx, user)
	if err != nil {
		return Board{}, err
	}
	board.Me = me
	return board, nil
}

func (s *Service) Friends(ctx context.Context, user string) (Board, error) {
	ids, err := s.friends.FriendIDs(ctx, user)
	if err != nil {
		return Board{}, fmt.Errorf("friend ids: %w", err)
	}
	ids = append(ids, user)
	scores, err := s.store.Scores(ctx, ids)
	if err != nil {
		return Board{}, fmt.Errorf("friend scores: %w", err)
	}
	players, err := s.players.Players(ctx, ids)
	if err != nil {
		return Board{}, fmt.Errorf("load players: %w", err)
	}
	entries := make([]Entry, 0, len(ids))
	for _, id := range ids {
		if p, ok := players[id]; ok {
			entries = append(entries, Entry{Player: p, Points: scores[id]})
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		if c := cmp.Compare(b.Points, a.Points); c != 0 {
			return c
		}
		if c := cmp.Compare(strings.ToLower(a.Player.Nickname), strings.ToLower(b.Player.Nickname)); c != 0 {
			return c
		}
		return cmp.Compare(a.Player.ID, b.Player.ID)
	})
	board := Board{Top: entries}
	for i := range entries {
		entries[i].Rank = i + 1
		if entries[i].Player.ID == user {
			me := entries[i]
			board.Me = &me
		}
	}
	return board, nil
}

func (s *Service) top(ctx context.Context) ([]Entry, error) {
	for attempt := 0; ; attempt++ {
		scores, err := s.store.Top(ctx, TopN)
		if err != nil {
			return nil, fmt.Errorf("top scores: %w", err)
		}
		entries, gone, err := s.resolve(ctx, scores)
		if err != nil {
			return nil, err
		}
		if len(gone) == 0 || attempt > 0 {
			return entries, nil
		}
		if err := s.store.Remove(ctx, gone...); err != nil {
			return nil, fmt.Errorf("remove deleted players: %w", err)
		}
	}
}

func (s *Service) position(ctx context.Context, user string) (*Entry, error) {
	score, found, err := s.store.Position(ctx, user)
	if err != nil {
		return nil, fmt.Errorf("player position: %w", err)
	}
	if !found {
		return nil, nil
	}
	entries, _, err := s.resolve(ctx, []Score{score})
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	return &entries[0], nil
}

func (s *Service) resolve(ctx context.Context, scores []Score) ([]Entry, []string, error) {
	ids := make([]string, len(scores))
	for i, sc := range scores {
		ids[i] = sc.UserID
	}
	players, err := s.players.Players(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("load players: %w", err)
	}
	entries := make([]Entry, 0, len(scores))
	var gone []string
	for _, sc := range scores {
		p, ok := players[sc.UserID]
		if !ok {
			gone = append(gone, sc.UserID)
			continue
		}
		entries = append(entries, Entry{Player: p, Points: sc.Points, Rank: sc.Rank})
	}
	return entries, gone, nil
}
