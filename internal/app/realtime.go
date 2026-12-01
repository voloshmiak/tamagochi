package app

import (
	"context"

	"github.com/voloshmiak/tamagochi/internal/realtime"
	"github.com/voloshmiak/tamagochi/internal/social"
)

// friendsAccess пускає в канал pet:<ownerId> самого власника і його друзів (FR-SOC-04).
// Запит, що ще не прийнятий, і блокування доступу не дають.
type friendsAccess struct {
	social *social.Service
}

var _ realtime.AccessChecker = friendsAccess{}

func (a friendsAccess) CanView(ctx context.Context, viewer, owner string) (bool, error) {
	if viewer == owner {
		return true, nil
	}
	return a.social.AreFriends(ctx, viewer, owner)
}
