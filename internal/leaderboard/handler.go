package leaderboard

import (
	"net/http"

	"github.com/voloshmiak/tamagochi/internal/api/oapi"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) GetGlobalLeaderboard(w http.ResponseWriter, r *http.Request) {
	board, err := h.svc.Global(r.Context(), httpx.UserID(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, boardView(board))
}

func (h *Handler) GetFriendsLeaderboard(w http.ResponseWriter, r *http.Request) {
	board, err := h.svc.Friends(r.Context(), httpx.UserID(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out := oapi.FriendsLeaderboard{Entries: make([]oapi.LeaderboardEntry, len(board.Top))}
	for i, e := range board.Top {
		out.Entries[i] = entryView(e)
	}
	if board.Me != nil {
		out.Me = entryView(*board.Me)
	}
	httpx.JSON(w, http.StatusOK, out)
}

func boardView(b Board) oapi.Leaderboard {
	out := oapi.Leaderboard{Top: make([]oapi.LeaderboardEntry, len(b.Top))}
	for i, e := range b.Top {
		out.Top[i] = entryView(e)
	}
	if b.Me != nil {
		me := entryView(*b.Me)
		out.Me = &me
	}
	return out
}

func entryView(e Entry) oapi.LeaderboardEntry {
	return oapi.LeaderboardEntry{
		Rank:  e.Rank,
		Score: e.Points,
		Player: oapi.Player{
			Id:       e.Player.ID,
			Nickname: e.Player.Nickname,
			Avatar:   oapi.Avatar(e.Player.Avatar),
		},
	}
}
