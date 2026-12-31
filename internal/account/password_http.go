package account

import (
	"errors"
	"net/http"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
	"github.com/pitaya-md/sync/internal/platform/pages"
	"github.com/rs/zerolog/log"
)

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	salt, saltErr := httpx.DecodeOptionalBase64(req.KDFSalt)
	encrypted, encErr := httpx.DecodeOptionalBase64(req.EncryptedPrivateKey)
	if saltErr != nil || encErr != nil {
		httpx.WriteError(w, http.StatusBadRequest, "key fields must be base64 encoded")
		return
	}
	claims := httpx.ClaimsFromContext(r.Context())
	if err := h.accounts.ChangePassword(r.Context(), ChangePasswordInput{
		UserID:              claims.UserID,
		DeviceID:            claims.DeviceID,
		PageSession:         httpx.AccountSessionHash(r.Context()),
		CurrentPassword:     req.CurrentPassword,
		ClientIP:            middleware.ClientIPFrom(r),
		NewPassword:         req.NewPassword,
		KDFSalt:             salt,
		EncryptedPrivateKey: encrypted,
	}); err != nil {
		handleAccountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.accounts.ForgotPassword(r.Context(), req.Email); err != nil {
		log.Error().Err(err).Msg("forgot password failed")
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "reset_sent_if_account_exists"})
}

type resetCodeRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type resetCodeResponse struct {
	Token     string `json:"token"`
	ExpiresIn int    `json:"expires_in"`
}

func (h *Handler) ExchangeResetCode(w http.ResponseWriter, r *http.Request) {
	var req resetCodeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	exchanged, err := h.accounts.ExchangeResetCode(r.Context(), req.Email, req.Code)
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resetCodeResponse{Token: exchanged.Token, ExpiresIn: exchanged.ExpiresIn})
}

func (h *Handler) PrepareResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPrepareRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	preview, err := h.accounts.PrepareReset(r.Context(), req.Token)
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resetPrepareResponse{
		Email:                     preview.Email,
		HasIdentity:               preview.HasIdentity,
		PublicKey:                 httpx.EncodeBase64(preview.PublicKey),
		RecoveryWrappedPrivateKey: httpx.EncodeBase64(preview.RecoveryWrappedPrivateKey),
	})
}

func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	req, isJSON := readTokenRequest(r)
	keys, err := req.keyMaterial()
	if err == nil {
		err = h.accounts.ResetPassword(r.Context(), ResetPasswordInput{Token: req.Token, Password: req.Password, Keys: keys})
	}
	if errors.Is(err, domain.ErrInvalidInput) && !isJSON {
		pages.Notice(w, r, http.StatusBadRequest, "reset.invalid.title", "reset.invalid")
		return
	}
	h.respondTokenAction(w, r, isJSON, err, "", func(locale string) pages.Data {
		return pages.Data{
			Icon:    "shield",
			Tone:    "ok",
			Title:   pages.Text(locale, "reset.done.title"),
			Message: pages.Text(locale, "reset.done"),
			Actions: []pages.Action{pages.OpenPitaya(locale)},
			Fine:    pages.Text(locale, "reset.done.fine"),
		}
	})
}
