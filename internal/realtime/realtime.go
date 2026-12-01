package realtime

import "context"

type Broker interface {
	Publish(ctx context.Context, topic string, msg []byte) error
	Subscribe(ctx context.Context, topic string) (<-chan []byte, func())
}

func PetTopic(ownerID string) string { return "pet:" + ownerID }

const LeaderboardTopic = "leaderboard"

type Message struct {
	Type string `json:"type"`
	// Topic — канал, з якого прийшла подія (pet:<ownerId>): клієнт, підписаний і на свого
	// улюбленця, і на улюбленців друзів, так розрізняє, чий це стан (FR-SOC-04)
	Topic string `json:"topic,omitempty"`
	Data  any    `json:"data"`
}

const (
	TypePetUpdated = "pet.updated"
	TypeReplica    = "pet.replica"

	TypeLeaderboardUpdated = "leaderboard.updated"
)

// AccessChecker вирішує, чи може viewer дивитися на улюбленця owner.
// У застосунку це «сам власник або друг» (app.friendsAccess, FR-SOC-04).
type AccessChecker interface {
	CanView(ctx context.Context, viewer, owner string) (bool, error)
}
