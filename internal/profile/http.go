package profile

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/rs/zerolog/log"
)

const publicCache = "public, max-age=300"

type Handler struct {
	profiles *Service
	avatars  bool
}

func NewHandler(profiles *Service, avatars bool) *Handler {
	return &Handler{profiles: profiles, avatars: avatars}
}

type startResponse struct {
	URL string `json:"url"`
}

type connectRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

type saveRequest struct {
	Enabled bool   `json:"enabled"`
	Bio     string `json:"bio"`
	Site    string `json:"site"`
}

type gitHubResponse struct {
	ID          int64  `json:"id"`
	Login       string `json:"login"`
	ConnectedAt string `json:"connected_at"`
}

type profileResponse struct {
	Enabled bool            `json:"enabled"`
	Bio     string          `json:"bio"`
	Site    string          `json:"site"`
	GitHub  *gitHubResponse `json:"github"`
}

type publishedResponse struct {
	GitHubID  int64  `json:"github_id"`
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Bio       string `json:"bio"`
	Site      string `json:"site"`
}

func (h *Handler) StartGitHub(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, startResponse{URL: h.profiles.StartGitHub(httpx.AccountSessionHash(r.Context()))})
}

func (h *Handler) ConnectGitHub(w http.ResponseWriter, r *http.Request) {
	var req connectRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	ctx := r.Context()
	h.respond(w, r)(h.profiles.ConnectGitHub(ctx, httpx.ClaimsFromContext(ctx).UserID, httpx.AccountSessionHash(ctx), req.State, req.Code))
}

func (h *Handler) DisconnectGitHub(w http.ResponseWriter, r *http.Request) {
	if err := h.profiles.DisconnectGitHub(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r)(h.profiles.Get(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID))
}

func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	var req saveRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	h.respond(w, r)(h.profiles.Save(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, domain.ProfileText(req)))
}

func (h *Handler) Published(w http.ResponseWriter, r *http.Request) {
	profile, err := h.profiles.Published(r.Context(), chi.URLParam(r, "login"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	response := publishedResponse{
		GitHubID: profile.GitHub.ID, Login: profile.GitHub.Login, Name: profile.Name, Bio: profile.Bio, Site: profile.Site,
	}
	if h.avatars && profile.AvatarKey != "" {
		response.AvatarURL = "/profiles/v1/" + url.PathEscape(profile.GitHub.Login) + "/avatar/" + avatarFile(profile.AvatarKey)
	}
	w.Header().Set("Cache-Control", publicCache)
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) Avatar(w http.ResponseWriter, r *http.Request) {
	reader, err := h.profiles.OpenAvatar(r.Context(), chi.URLParam(r, "login"), chi.URLParam(r, "file"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer reader.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", publicCache)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request) func(*domain.Profile, error) {
	return func(profile *domain.Profile, err error) {
		if err != nil {
			writeError(w, r, err)
			return
		}
		response := profileResponse{Enabled: profile.Enabled, Bio: profile.Bio, Site: profile.Site}
		if github := profile.GitHub; github != nil {
			response.GitHub = &gitHubResponse{ID: github.ID, Login: github.Login, ConnectedAt: github.ConnectedAt.UTC().Format(time.RFC3339)}
		}
		httpx.WriteJSON(w, http.StatusOK, response)
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	known := httpx.WriteDomainError(w, err)
	if !known {
		httpx.WriteInternalError(w)
	}
	if !known || errors.Is(err, domain.ErrGitHubUnavailable) {
		log.Error().Err(err).Str("path", chi.RouteContext(r.Context()).RoutePattern()).Msg("profile request failed")
	}
}
