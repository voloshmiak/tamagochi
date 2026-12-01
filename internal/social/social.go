package social

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/text"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusAccepted Status = "accepted"
	StatusBlocked  Status = "blocked"
)

const (
	SearchMinLength = 2
	SearchLimit     = 10
)

// Relation — зв'язок двох гравців. From — той, хто надіслав запит.
type Relation struct {
	From      string
	To        string
	Status    Status
	CreatedAt time.Time
}

// Player — те, що інші гравці бачать про гравця під час пошуку.
type Player struct {
	ID       string
	Nickname string
	Avatar   string
}

// PetSummary — короткий стан улюбленця друга (FR-SOC-03).
type PetSummary struct {
	Name        string
	Appearance  string
	Stage       string
	Satiety     int
	Mood        int
	Energy      int
	Cleanliness int
}

// Friend — друг і його улюбленець; Pet == nil, якщо улюбленця ще немає.
type Friend struct {
	Player
	Pet *PetSummary
}

// IncomingRequest — запит у друзі, який гравець отримав і ще не розглянув.
type IncomingRequest struct {
	From      Player
	CreatedAt time.Time
}

var (
	ErrPlayerNotFound = fmt.Errorf("%w: player", apperr.ErrNotFound)
	ErrSelfRequest    = fmt.Errorf("%w: cannot send a friend request to yourself", apperr.ErrInvalid)
	ErrSearchTooShort = fmt.Errorf("%w: search query must be at least %d characters", apperr.ErrInvalid, SearchMinLength)
	ErrRequestExists  = fmt.Errorf("%w: friend request already sent", apperr.ErrConflict)
	ErrIncomingExists = fmt.Errorf("%w: this player has already sent you a friend request", apperr.ErrConflict)
	ErrAlreadyFriends = fmt.Errorf("%w: you are already friends", apperr.ErrConflict)
	ErrCannotRequest  = fmt.Errorf("%w: cannot send a friend request to this player", apperr.ErrConflict)
	ErrNoRequest      = fmt.Errorf("%w: friend request", apperr.ErrNotFound)
	ErrSelfBlock      = fmt.Errorf("%w: cannot block yourself", apperr.ErrInvalid)
	ErrNotBlocked     = fmt.Errorf("%w: player is not blocked", apperr.ErrNotFound)
	// ErrNotFriends — чужий улюбленець прихований (FR-SOC-05). Однакова відповідь для недруга,
	// заблокованого й неіснуючого гравця, щоб не можна було дізнатися, хто є в грі.
	ErrNotFriends  = fmt.Errorf("%w: only friends can see this pet", apperr.ErrForbidden)
	ErrPetNotFound = fmt.Errorf("%w: pet", apperr.ErrNotFound)
)

// Repository зберігає зв'язки. Get шукає зв'язок пари в будь-якому напрямку.
// Create повертає ErrRequestExists, якщо зв'язок цієї пари вже є.
type Repository interface {
	Get(ctx context.Context, a, b string) (Relation, bool, error)
	Create(ctx context.Context, r Relation) error
	// Incoming повертає запити, надіслані гравцю user, які ще очікують відповіді (новіші першими)
	Incoming(ctx context.Context, user string) ([]Relation, error)
	// AcceptRequest робить очікуваний запит from → to дружбою; false, якщо такого запиту немає
	AcceptRequest(ctx context.Context, from, to string) (bool, error)
	// DeleteRequest видаляє очікуваний запит from → to; false, якщо такого запиту немає
	DeleteRequest(ctx context.Context, from, to string) (bool, error)
	// FriendIDs повертає id гравців, з якими user має прийняту дружбу
	FriendIDs(ctx context.Context, user string) ([]string, error)
	// Block замінює будь-який зв'язок пари (дружбу, запит) блокуванням blocker → blocked.
	// Якщо пару вже заблокував хтось із двох, нічого не змінює.
	Block(ctx context.Context, blocker, blocked string, at time.Time) error
	// Unblock знімає блокування blocker → blocked; false, якщо його не було
	Unblock(ctx context.Context, blocker, blocked string) (bool, error)
	// BlockedIDs повертає id гравців, яких заблокував blocker (новіші першими)
	BlockedIDs(ctx context.Context, blocker string) ([]string, error)
}

// UserDirectory — доступ до гравців з модуля auth без прямої залежності від нього.
type UserDirectory interface {
	ByID(ctx context.Context, id string) (Player, error)
	ByNickname(ctx context.Context, nickname string) (Player, error)
	SearchByNickname(ctx context.Context, prefix string, limit int) ([]Player, error)
}

// PetDirectory — доступ до улюбленців з модуля pets без прямої залежності від нього.
// found == false, якщо в гравця ще немає улюбленця.
type PetDirectory interface {
	PetSummary(ctx context.Context, ownerID string) (pet PetSummary, found bool, err error)
}

type Notifier interface {
	FriendRequest(ctx context.Context, from, to string)
}

type Service struct {
	repo     Repository
	users    UserDirectory
	pets     PetDirectory
	notifier Notifier
	clock    clock.Clock
}

func NewService(repo Repository, users UserDirectory, pets PetDirectory, n Notifier, c clock.Clock) *Service {
	return &Service{repo: repo, users: users, pets: pets, notifier: n, clock: c}
}

// Search повертає гравців, чий нікнейм починається з query, крім самого гравця.
func (s *Service) Search(ctx context.Context, viewer, query string) ([]Player, error) {
	query, ok := text.Clean(query)
	if !ok || utf8.RuneCountInString(query) < SearchMinLength {
		return nil, ErrSearchTooShort
	}
	// беремо на одного більше: серед результатів може бути сам гравець
	found, err := s.users.SearchByNickname(ctx, query, SearchLimit+1)
	if err != nil {
		return nil, err
	}
	players := make([]Player, 0, len(found))
	for _, p := range found {
		if p.ID == viewer {
			continue
		}
		players = append(players, p)
		if len(players) == SearchLimit {
			break
		}
	}
	return players, nil
}

// SendRequest надсилає запит у друзі гравцю з нікнеймом nickname (FR-SOC-01).
// Запит собі й повторний запит відхиляються.
func (s *Service) SendRequest(ctx context.Context, from, nickname string) (Relation, Player, error) {
	to, err := s.users.ByNickname(ctx, strings.TrimSpace(nickname))
	if err != nil {
		return Relation{}, Player{}, err
	}
	if to.ID == from {
		return Relation{}, Player{}, ErrSelfRequest
	}

	existing, found, err := s.repo.Get(ctx, from, to.ID)
	if err != nil {
		return Relation{}, Player{}, err
	}
	if found {
		return Relation{}, Player{}, existsError(existing, from)
	}

	r := Relation{From: from, To: to.ID, Status: StatusPending, CreatedAt: s.clock.Now()}
	if err := s.repo.Create(ctx, r); err != nil {
		return Relation{}, Player{}, err
	}
	if s.notifier != nil {
		s.notifier.FriendRequest(ctx, from, to.ID)
	}
	return r, to, nil
}

// existsError пояснює, чому новий запит неможливий, якщо зв'язок уже є.
func existsError(r Relation, from string) error {
	switch {
	case r.Status == StatusAccepted:
		return ErrAlreadyFriends
	case r.Status == StatusPending && r.From == from:
		return ErrRequestExists
	case r.Status == StatusPending:
		return ErrIncomingExists
	default:
		// блокування не розкриваємо
		return ErrCannotRequest
	}
}

// IncomingRequests повертає запити в друзі, які гравець отримав (FR-SOC-02).
func (s *Service) IncomingRequests(ctx context.Context, user string) ([]IncomingRequest, error) {
	relations, err := s.repo.Incoming(ctx, user)
	if err != nil {
		return nil, err
	}
	requests := make([]IncomingRequest, 0, len(relations))
	for _, r := range relations {
		from, err := s.users.ByID(ctx, r.From)
		if errors.Is(err, ErrPlayerNotFound) {
			continue // акаунт відправника видалили
		}
		if err != nil {
			return nil, err
		}
		requests = append(requests, IncomingRequest{From: from, CreatedAt: r.CreatedAt})
	}
	return requests, nil
}

// Accept приймає запит у друзі, який гравець from надіслав гравцю user (FR-SOC-02).
// Прийняти можна лише запит, адресований собі.
func (s *Service) Accept(ctx context.Context, user, from string) error {
	ok, err := s.repo.AcceptRequest(ctx, from, user)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoRequest
	}
	return nil
}

// Decline відхиляє запит від гравця from. Запис видаляється, тож пізніше from зможе надіслати запит знову.
func (s *Service) Decline(ctx context.Context, user, from string) error {
	ok, err := s.repo.DeleteRequest(ctx, from, user)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoRequest
	}
	return nil
}

func (s *Service) Remove(ctx context.Context, user, friend string) error {
	return apperr.ErrNotImplemented
}

// Block блокує гравця other (FR-SOC-05): дружба й запити між ними зникають,
// other більше не може надіслати запит у друзі й не бачить улюбленця user.
func (s *Service) Block(ctx context.Context, user, other string) error {
	if user == other {
		return ErrSelfBlock
	}
	if _, err := s.users.ByID(ctx, other); err != nil {
		return err
	}
	return s.repo.Block(ctx, user, other, s.clock.Now())
}

// Unblock знімає блокування. Дружба при цьому не повертається: треба надіслати новий запит.
func (s *Service) Unblock(ctx context.Context, user, other string) error {
	ok, err := s.repo.Unblock(ctx, user, other)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotBlocked
	}
	return nil
}

// Blocked повертає гравців, яких заблокував user.
func (s *Service) Blocked(ctx context.Context, user string) ([]Player, error) {
	ids, err := s.repo.BlockedIDs(ctx, user)
	if err != nil {
		return nil, err
	}
	players := make([]Player, 0, len(ids))
	for _, id := range ids {
		p, err := s.users.ByID(ctx, id)
		if errors.Is(err, ErrPlayerNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		players = append(players, p)
	}
	return players, nil
}

// PlayerPet повертає улюбленця гравця owner, якщо viewer — сам owner або його друг (FR-SOC-05).
// Решта отримує ErrNotFriends (403).
func (s *Service) PlayerPet(ctx context.Context, viewer, owner string) (PetSummary, error) {
	if viewer != owner {
		friends, err := s.AreFriends(ctx, viewer, owner)
		if err != nil {
			return PetSummary{}, err
		}
		if !friends {
			return PetSummary{}, ErrNotFriends
		}
	}
	pet, found, err := s.pets.PetSummary(ctx, owner)
	if err != nil {
		return PetSummary{}, err
	}
	if !found {
		return PetSummary{}, ErrPetNotFound
	}
	return pet, nil
}

func (s *Service) AreFriends(ctx context.Context, a, b string) (bool, error) {
	r, found, err := s.repo.Get(ctx, a, b)
	if err != nil {
		return false, err
	}
	return found && r.Status == StatusAccepted, nil
}

// Friends повертає id друзів гравця (для рейтингу та обміну).
func (s *Service) Friends(ctx context.Context, user string) ([]string, error) {
	return s.repo.FriendIDs(ctx, user)
}

// FriendList повертає друзів гравця з коротким станом їхніх улюбленців (FR-SOC-03),
// відсортованих за нікнеймом.
func (s *Service) FriendList(ctx context.Context, user string) ([]Friend, error) {
	ids, err := s.repo.FriendIDs(ctx, user)
	if err != nil {
		return nil, err
	}
	friends := make([]Friend, 0, len(ids))
	for _, id := range ids {
		p, err := s.users.ByID(ctx, id)
		if errors.Is(err, ErrPlayerNotFound) {
			continue // акаунт видалили між запитами
		}
		if err != nil {
			return nil, err
		}
		f := Friend{Player: p}
		pet, found, err := s.pets.PetSummary(ctx, id)
		if err != nil {
			return nil, err
		}
		if found {
			f.Pet = &pet
		}
		friends = append(friends, f)
	}
	sort.Slice(friends, func(i, j int) bool {
		return strings.ToLower(friends[i].Nickname) < strings.ToLower(friends[j].Nickname)
	})
	return friends, nil
}
