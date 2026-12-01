package app

import (
	"context"
	"errors"
	"math"

	"github.com/voloshmiak/tamagochi/internal/auth"
	"github.com/voloshmiak/tamagochi/internal/pets"
	"github.com/voloshmiak/tamagochi/internal/social"
)

// socialDirectory дає модулю social доступ до гравців з auth,
// щоб social не залежав від auth напряму.
type socialDirectory struct {
	users auth.UserRepository
}

var _ social.UserDirectory = socialDirectory{}

func (d socialDirectory) ByID(ctx context.Context, id string) (social.Player, error) {
	u, err := d.users.ByID(ctx, id)
	if errors.Is(err, auth.ErrUserNotFound) {
		return social.Player{}, social.ErrPlayerNotFound
	}
	if err != nil {
		return social.Player{}, err
	}
	return social.Player{ID: u.ID, Nickname: u.Nickname, Avatar: u.Avatar}, nil
}

func (d socialDirectory) ByNickname(ctx context.Context, nickname string) (social.Player, error) {
	u, err := d.users.ByNickname(ctx, nickname)
	if errors.Is(err, auth.ErrUserNotFound) {
		return social.Player{}, social.ErrPlayerNotFound
	}
	if err != nil {
		return social.Player{}, err
	}
	return social.Player{ID: u.ID, Nickname: u.Nickname, Avatar: u.Avatar}, nil
}

func (d socialDirectory) SearchByNickname(ctx context.Context, prefix string, limit int) ([]social.Player, error) {
	users, err := d.users.SearchByNickname(ctx, prefix, limit)
	if err != nil {
		return nil, err
	}
	players := make([]social.Player, len(users))
	for i, u := range users {
		players[i] = social.Player{ID: u.ID, Nickname: u.Nickname, Avatar: u.Avatar}
	}
	return players, nil
}

type petDirectory struct {
	pets *pets.Service
}

var _ social.PetDirectory = petDirectory{}

func (d petDirectory) PetSummary(ctx context.Context, ownerID string) (social.PetSummary, bool, error) {
	p, err := d.pets.Get(ctx, ownerID)
	if errors.Is(err, pets.ErrPetNotFound) {
		return social.PetSummary{}, false, nil
	}
	if err != nil {
		return social.PetSummary{}, false, err
	}
	round := func(v float64) int { return int(math.Round(v)) }
	return social.PetSummary{
		Name:        p.Name,
		Appearance:  p.Appearance,
		Stage:       string(p.Stage(d.pets.Now())),
		Satiety:     round(p.Stats.Satiety),
		Mood:        round(p.Stats.Mood),
		Energy:      round(p.Stats.Energy),
		Cleanliness: round(p.Stats.Cleanliness),
	}, true, nil
}
