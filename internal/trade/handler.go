package trade

import (
	"context"
	"net/http"

	"github.com/voloshmiak/tamagochi/internal/api/oapi"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

type PlayerNames interface {
	Nickname(ctx context.Context, userID string) (string, error)
}

type Handler struct {
	svc   *Service
	names PlayerNames
}

func NewHandler(svc *Service, names PlayerNames) *Handler {
	return &Handler{svc: svc, names: names}
}

func (h *Handler) CreateTradeOffer(w http.ResponseWriter, r *http.Request) {
	var req oapi.CreateTradeOfferJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	o, err := h.svc.Create(r.Context(), httpx.UserID(r.Context()), req.ToUserId, req.Give, req.Want)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	views, err := h.views(r.Context(), []*Offer{o})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, views[0])
}

func (h *Handler) ListActiveTradeOffers(w http.ResponseWriter, r *http.Request) {
	offers, err := h.svc.Active(r.Context(), httpx.UserID(r.Context()))
	h.writeList(w, r, offers, err)
}

func (h *Handler) ListTradeHistory(w http.ResponseWriter, r *http.Request) {
	offers, err := h.svc.History(r.Context(), httpx.UserID(r.Context()))
	h.writeList(w, r, offers, err)
}

func (h *Handler) AcceptTradeOffer(w http.ResponseWriter, r *http.Request, offerId oapi.OfferId, params oapi.AcceptTradeOfferParams) {
	key := ""
	if params.IdempotencyKey != nil {
		key = *params.IdempotencyKey
	}
	o, err := h.svc.Accept(r.Context(), httpx.UserID(r.Context()), offerId, key)
	h.writeOne(w, r, o, err)
}

func (h *Handler) DeclineTradeOffer(w http.ResponseWriter, r *http.Request, offerId oapi.OfferId) {
	o, err := h.svc.Decline(r.Context(), httpx.UserID(r.Context()), offerId)
	h.writeOne(w, r, o, err)
}

func (h *Handler) CancelTradeOffer(w http.ResponseWriter, r *http.Request, offerId oapi.OfferId) {
	o, err := h.svc.Cancel(r.Context(), httpx.UserID(r.Context()), offerId)
	h.writeOne(w, r, o, err)
}

func (h *Handler) writeOne(w http.ResponseWriter, r *http.Request, o *Offer, err error) {
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	views, err := h.views(r.Context(), []*Offer{o})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, views[0])
}

func (h *Handler) writeList(w http.ResponseWriter, r *http.Request, offers []*Offer, err error) {
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	views, err := h.views(r.Context(), offers)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, oapi.TradeOfferList{Offers: views})
}

func (h *Handler) views(ctx context.Context, offers []*Offer) ([]oapi.TradeOffer, error) {
	names := make(map[string]string)
	party := func(id string) (oapi.TradeParty, error) {
		if _, ok := names[id]; !ok {
			n, err := h.names.Nickname(ctx, id)
			if err != nil {
				return oapi.TradeParty{}, err
			}
			names[id] = n
		}
		return oapi.TradeParty{Id: id, Nickname: names[id]}, nil
	}
	out := make([]oapi.TradeOffer, len(offers))
	for i, o := range offers {
		from, err := party(o.FromUser)
		if err != nil {
			return nil, err
		}
		to, err := party(o.ToUser)
		if err != nil {
			return nil, err
		}
		v := oapi.TradeOffer{
			Id:        o.ID,
			From:      from,
			To:        to,
			Give:      nonNil(o.Give),
			Want:      nonNil(o.Want),
			Status:    oapi.TradeStatus(o.Status),
			CreatedAt: o.CreatedAt,
			ExpiresAt: o.ExpiresAt,
		}
		if o.FailReason != "" {
			reason := oapi.TradeOfferFailReason(o.FailReason)
			v.FailReason = &reason
		}
		if !o.ClosedAt.IsZero() {
			v.ClosedAt = &o.ClosedAt
		}
		out[i] = v
	}
	return out, nil
}
