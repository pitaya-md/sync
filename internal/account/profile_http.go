package account

import (
	"net/http"

	"github.com/pitaya-md/sync/internal/platform/httpx"
)

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, err := h.accounts.Me(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToAccountResponse(user))
}

func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	var req updateProfileRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	user, err := h.accounts.UpdateProfile(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, UpdateProfileInput{
		DisplayName: req.DisplayName,
		Locale:      req.Locale,
	})
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToAccountResponse(user))
}
