package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/voloshmiak/tamagochi/internal/api/oapi"
	"github.com/voloshmiak/tamagochi/internal/platform/apperr"
	"github.com/voloshmiak/tamagochi/internal/platform/clock"
	"github.com/voloshmiak/tamagochi/internal/platform/httpx"
)

const (
	refreshCookie = "refresh_token"
	refreshPath   = "/api/v1/auth"
)

type Handler struct {
	svc          *Service
	secureCookie bool
	appURL       string
	providers    map[string]OAuthProvider
	stateSecret  []byte
	clock        clock.Clock
}

type HandlerOptions struct {
	SecureCookie bool
	AppURL       string
	Providers    []OAuthProvider
	StateSecret  []byte
	Clock        clock.Clock
}

func NewHandler(svc *Service, o HandlerOptions) *Handler {
	h := &Handler{
		svc:          svc,
		secureCookie: o.SecureCookie,
		appURL:       o.AppURL,
		providers:    make(map[string]OAuthProvider, len(o.Providers)),
		stateSecret:  o.StateSecret,
		clock:        o.Clock,
	}
	if h.clock == nil {
		h.clock = clock.System{}
	}
	for _, p := range o.Providers {
		h.providers[p.Name()] = p
	}
	return h
}

func newUserView(u User) oapi.User {
	return oapi.User{
		Id:            u.ID,
		Email:         u.Email,
		Nickname:      u.Nickname,
		EmailVerified: u.EmailVerified,
		CreatedAt:     u.CreatedAt,
		Avatar:        oapi.Avatar(u.Avatar),
	}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req oapi.RegisterJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	u, err := h.svc.Register(r.Context(), RegisterInput{
		Email:    string(req.Email),
		Password: req.Password,
		Nickname: req.Nickname,
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, newUserView(u))
}

func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request, params oapi.VerifyEmailParams) {
	result := "1"
	if err := h.svc.VerifyEmail(r.Context(), params.Token); err != nil {
		if !errors.Is(err, apperr.ErrInvalid) {
			httpx.Error(w, r, err)
			return
		}
		result = "0"
	}
	http.Redirect(w, r, h.appURL+"/?verified="+result, http.StatusSeeOther)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req oapi.LoginJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	u, t, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	h.setCookies(w, t)
	httpx.JSON(w, http.StatusOK, newUserView(u))
}

func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req oapi.ForgotPasswordJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.RequestPasswordReset(r.Context(), req.Email); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req oapi.ResetPasswordJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(refreshCookie)
	if err != nil {
		httpx.Error(w, r, ErrInvalidCredentials)
		return
	}
	t, err := h.svc.Refresh(r.Context(), c.Value)
	if err != nil {
		if errors.Is(err, apperr.ErrUnauthorized) {
			h.clearCookies(w)
		}
		httpx.Error(w, r, err)
		return
	}
	h.setCookies(w, t)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(refreshCookie); err == nil {
		if err := h.svc.Logout(r.Context(), c.Value); err != nil {
			httpx.Error(w, r, err)
			return
		}
	}
	h.clearCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.User(r.Context(), httpx.UserID(r.Context()))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newUserView(u))
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var req oapi.UpdateMeJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	in := ProfileUpdate{Nickname: req.Nickname}
	if req.Avatar != nil {
		avatar := string(*req.Avatar)
		in.Avatar = &avatar
	}
	u, err := h.svc.UpdateProfile(r.Context(), httpx.UserID(r.Context()), in)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newUserView(u))
}

func (h *Handler) DeleteMe(w http.ResponseWriter, r *http.Request) {
	var req oapi.DeleteMeJSONRequestBody
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	refresh := ""
	if c, err := r.Cookie(refreshCookie); err == nil {
		refresh = c.Value
	}
	if err := h.svc.DeleteAccount(r.Context(), httpx.UserID(r.Context()), req.Nickname, refresh); err != nil {
		httpx.Error(w, r, err)
		return
	}
	h.clearCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) clearCookies(w http.ResponseWriter) {
	for _, name := range []string{httpx.AccessCookie, refreshCookie} {
		http.SetCookie(w, h.cookie(name, "", time.Unix(0, 0)))
	}
}

func (h *Handler) setCookies(w http.ResponseWriter, t Tokens) {
	http.SetCookie(w, h.cookie(httpx.AccessCookie, t.Access, t.AccessExpires))
	http.SetCookie(w, h.cookie(refreshCookie, t.Refresh, t.RefreshExpires))
}

func (h *Handler) cookie(name, value string, expires time.Time) *http.Cookie {
	path := "/"
	if name == refreshCookie {
		path = refreshPath
	}
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
	}
}
