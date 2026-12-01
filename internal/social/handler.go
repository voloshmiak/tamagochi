package social

import (
	"net/http"

	"github.com/voloshmiak/tamagochi/internal/api/oapi"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func playerView(p Player) oapi.Player {
	return oapi.Player{Id: p.ID, Nickname: p.Nickname, Avatar: oapi.Avatar(p.Avatar)}
}

func (h *Handler) SearchPlayers(w http.ResponseWriter, r *http.Request, params oapi.SearchPlayersParams) {
	players, err := h.svc.Search(r.Context(), httpx.UserID(r.Context()), params.Nickname)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out := oapi.PlayerList{Players: make([]oapi.Player, len(players))}
	for i, p := range players {
		out.Players[i] = playerView(p)
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) SendFriendRequest(w http.ResponseWriter, r *http.Request) {
	var req oapi.SendFriendRequestJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	rel, to, err := h.svc.SendRequest(r.Context(), httpx.UserID(r.Context()), req.Nickname)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, oapi.FriendRequest{
		To:        playerView(to),
		CreatedAt: rel.CreatedAt,
	})
}

func (h *Handler) ListFriendRequests(w http.ResponseWriter, r *http.Request) {
	requests, err := h.svc.IncomingRequests(r.Context(), httpx.UserID(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out := oapi.IncomingFriendRequestList{Requests: make([]oapi.IncomingFriendRequest, len(requests))}
	for i, req := range requests {
		out.Requests[i] = oapi.IncomingFriendRequest{From: playerView(req.From), CreatedAt: req.CreatedAt}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) AcceptFriendRequest(w http.ResponseWriter, r *http.Request, userId string) {
	if err := h.svc.Accept(r.Context(), httpx.UserID(r.Context()), userId); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeclineFriendRequest(w http.ResponseWriter, r *http.Request, userId string) {
	if err := h.svc.Decline(r.Context(), httpx.UserID(r.Context()), userId); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListFriends(w http.ResponseWriter, r *http.Request) {
	friends, err := h.svc.FriendList(r.Context(), httpx.UserID(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out := oapi.FriendList{Friends: make([]oapi.Friend, len(friends))}
	for i, f := range friends {
		item := oapi.Friend{Id: f.ID, Nickname: f.Nickname, Avatar: oapi.Avatar(f.Avatar)}
		if f.Pet != nil {
			pet := petView(*f.Pet)
			item.Pet = &pet
		}
		out.Friends[i] = item
	}
	httpx.JSON(w, http.StatusOK, out)
}

func petView(p PetSummary) oapi.FriendPet {
	return oapi.FriendPet{
		Name:       p.Name,
		Appearance: p.Appearance,
		Stage:      oapi.Stage(p.Stage),
		Stats: oapi.Stats{
			Satiety:     p.Satiety,
			Mood:        p.Mood,
			Energy:      p.Energy,
			Cleanliness: p.Cleanliness,
		},
	}
}

func (h *Handler) GetPlayerPet(w http.ResponseWriter, r *http.Request, userId string) {
	pet, err := h.svc.PlayerPet(r.Context(), httpx.UserID(r.Context()), userId)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, petView(pet))
}

func (h *Handler) BlockPlayer(w http.ResponseWriter, r *http.Request, userId string) {
	if err := h.svc.Block(r.Context(), httpx.UserID(r.Context()), userId); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) UnblockPlayer(w http.ResponseWriter, r *http.Request, userId string) {
	if err := h.svc.Unblock(r.Context(), httpx.UserID(r.Context()), userId); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListBlockedPlayers(w http.ResponseWriter, r *http.Request) {
	players, err := h.svc.Blocked(r.Context(), httpx.UserID(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	out := oapi.PlayerList{Players: make([]oapi.Player, len(players))}
	for i, p := range players {
		out.Players[i] = playerView(p)
	}
	httpx.JSON(w, http.StatusOK, out)
}
