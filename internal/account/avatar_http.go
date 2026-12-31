package account

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

func (h *Handler) SetAvatar(w http.ResponseWriter, r *http.Request) {
	user, err := h.accounts.SetAvatar(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, r.Body)
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToAccountResponse(user))
}

func (h *Handler) DeleteAvatar(w http.ResponseWriter, r *http.Request) {
	if err := h.accounts.DeleteAvatar(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID); err != nil {
		handleAccountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ServeAvatar(w http.ResponseWriter, r *http.Request) {
	userID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	file := chi.URLParam(r, "file")
	if match := r.Header.Get("If-None-Match"); match != "" && match == avatarETag(file) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	reader, err := h.accounts.OpenAvatar(r.Context(), userID, file)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		handleAccountError(w, err)
		return
	}
	defer reader.Close()

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", avatarETag(file))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

func avatarETag(file string) string {
	return `"` + strings.TrimSuffix(file, ".jpg") + `"`
}
