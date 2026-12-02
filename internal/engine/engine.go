package engine

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/voloshmiak/tamagochi/internal/auth"
	"github.com/voloshmiak/tamagochi/internal/brain"
	"github.com/voloshmiak/tamagochi/internal/notify"
	"github.com/voloshmiak/tamagochi/internal/pets"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/queue"
	"github.com/voloshmiak/tamagochi/internal/realtime"
	"github.com/voloshmiak/tamagochi/internal/replica"
)

type Nicknames interface {
	Nickname(ctx context.Context, userID string) (string, error)
}

type UserNicknames struct {
	Users auth.UserRepository
}

func (n UserNicknames) Nickname(ctx context.Context, userID string) (string, error) {
	u, err := n.Users.ByID(ctx, userID)
	return u.Nickname, err
}

type TradeExpirer interface {
	ExpireDue(ctx context.Context) (int, error)
}

type Deps struct {
	Pets    pets.PetRepository
	Trades  TradeExpirer
	Notify  *notify.Service
	Queue   queue.Enqueuer
	Users   Nicknames
	Clock   clock.Clock
	Replica *replica.Service
	Broker  realtime.Broker
	Metrics *ReplicaMetrics
}

const (
	ReplicaDeadline   = 10 * time.Second
	ReplicaDelivery   = time.Second
	ReplicaStaleAfter = time.Minute
)

type Engine struct {
	d Deps
}

func New(d Deps) *Engine { return &Engine{d: d} }

func (e *Engine) Register(r queue.Registrar) {
	r.Handle(queue.TaskPing, e.ping)
	r.Handle(queue.TaskLowStat, e.lowStat)
	r.Handle(queue.TaskNotify, e.notify)
	if e.d.Trades != nil {
		r.Handle(queue.TaskTradeExpire, e.tradeExpire)
	}
	if e.d.Replica != nil && e.d.Broker != nil {
		r.Handle(queue.TaskReplica, e.replica)
	}
}

func (e *Engine) ping(ctx context.Context, t queue.Task) error {
	var p PingPayload
	if err := decode(t, &p); err != nil {
		return err
	}
	slog.InfoContext(ctx, "ping task processed", "id", t.ID, "attempt", t.Attempt, "latency", e.d.Clock.Now().Sub(p.SentAt))
	return nil
}

func (e *Engine) lowStat(ctx context.Context, t queue.Task) error {
	var p LowStatPayload
	if err := decode(t, &p); err != nil {
		return err
	}
	pet, err := e.d.Pets.ByOwner(ctx, p.OwnerID)
	if errors.Is(err, pets.ErrPetNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !sameVersion(pet.UpdatedAt, p.Version) {
		return nil
	}
	now := e.d.Clock.Now()
	pet.Recompute(now)
	low := pet.LowStats(pets.LowStatThreshold)
	if len(low) == 0 {
		wait, _, ok := pet.TimeToThreshold(pets.LowStatThreshold)
		if !ok {
			return nil
		}
		return e.d.Queue.Enqueue(ctx, LowStatTask(p.OwnerID, p.Version, now.Add(wait)))
	}
	prefs, err := e.d.Notify.Preferences(ctx, p.OwnerID)
	if err != nil {
		return err
	}
	return e.deliver(ctx, notify.LowStat(p.OwnerID, prefs.Lang, pet.Name, string(low[0])))
}

func sameVersion(a, b time.Time) bool {
	return a.Truncate(time.Microsecond).Equal(b.Truncate(time.Microsecond))
}

func (e *Engine) tradeExpire(ctx context.Context, t queue.Task) error {
	var p TradeExpirePayload
	if err := decode(t, &p); err != nil {
		return err
	}
	n, err := e.d.Trades.ExpireDue(ctx)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "trade offers expired", "offer", p.OfferID, "closed", n)
	return nil
}

func (e *Engine) notify(ctx context.Context, t queue.Task) error {
	var p NotifyPayload
	if err := decode(t, &p); err != nil {
		return err
	}
	prefs, err := e.d.Notify.Preferences(ctx, p.UserID)
	if err != nil {
		return err
	}
	from, err := e.d.Users.Nickname(ctx, p.FromUserID)
	if errors.Is(err, auth.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var n notify.Notification
	switch p.Kind {
	case notify.KindFriendRequest:
		n = notify.FriendRequest(p.UserID, prefs.Lang, from)
	case notify.KindTrade:
		n = notify.TradeChanged(p.UserID, prefs.Lang, from, p.Status, p.OfferID)
	default:
		return errors.Join(queue.ErrSkipRetry, errors.New("unknown notification kind "+string(p.Kind)))
	}
	return e.deliver(ctx, n)
}

type ReplicaMessage struct {
	Text     string         `json:"text"`
	Source   replica.Source `json:"source"`
	Event    brain.Event    `json:"event"`
	Emotion  brain.Emotion  `json:"emotion"`
	Behavior brain.Behavior `json:"behavior"`
}

func (e *Engine) replica(ctx context.Context, t queue.Task) error {
	var p ReplicaPayload
	if err := decode(t, &p); err != nil {
		return err
	}
	if age := e.d.Clock.Now().Sub(p.RequestedAt); age > ReplicaStaleAfter {
		e.d.Metrics.Stale()
		slog.WarnContext(ctx, "replica dropped as stale", "owner", p.OwnerID, "age", age)
		return nil
	}
	pet, err := e.d.Pets.ByOwner(ctx, p.OwnerID)
	if errors.Is(err, pets.ErrPetNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	lang := ""
	if prefs, err := e.d.Notify.Preferences(ctx, p.OwnerID); err == nil {
		lang = prefs.Lang
	}
	left := ReplicaDeadline - ReplicaDelivery - e.d.Clock.Now().Sub(p.RequestedAt)
	genCtx, cancel := context.WithTimeout(ctx, max(left, 0))
	defer cancel()
	res, err := e.d.Replica.Reply(genCtx, replica.Request{UserID: p.OwnerID, PetName: pet.Name, Reaction: p.Reaction, Lang: lang})
	if err != nil {
		slog.WarnContext(ctx, "replica not generated", "owner", p.OwnerID, "event", p.Reaction.Event, "err", err)
		return nil
	}
	realtime.PublishJSON(ctx, e.d.Broker, realtime.PetTopic(p.OwnerID), realtime.Message{
		Type: realtime.TypeReplica,
		Data: ReplicaMessage{Text: res.Text, Source: res.Source, Event: p.Reaction.Event, Emotion: p.Reaction.Emotion, Behavior: p.Reaction.Behavior},
	})
	latency := e.d.Clock.Now().Sub(p.RequestedAt)
	e.d.Metrics.Observe(res.Source, latency)
	slog.InfoContext(ctx, "replica delivered", "owner", p.OwnerID, "source", res.Source, "latency", latency)
	return nil
}

func (e *Engine) deliver(ctx context.Context, n notify.Notification) error {
	res, err := e.d.Notify.Deliver(ctx, n)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "notification processed", "user", n.UserID, "kind", n.Kind, "result", res)
	return nil
}
