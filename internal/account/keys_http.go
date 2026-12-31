package account

import (
	"net/http"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
)

type keysResponse struct {
	KDFVersion          int     `json:"kdf_version"`
	KDFSalt             *string `json:"kdf_salt"`
	PublicKey           *string `json:"public_key"`
	EncryptedPrivateKey *string `json:"encrypted_private_key"`
	HasRecovery         bool    `json:"has_recovery"`
}

func toKeysResponse(user *domain.User) keysResponse {
	return keysResponse{
		KDFVersion:          user.KDFVersion,
		KDFSalt:             httpx.EncodeBase64(user.KDFSalt),
		PublicKey:           httpx.EncodeBase64(user.PublicKey),
		EncryptedPrivateKey: httpx.EncodeBase64(user.EncryptedPrivateKey),
		HasRecovery:         len(user.RecoveryWrappedPrivateKey) > 0,
	}
}

func (h *Handler) GetKeys(w http.ResponseWriter, r *http.Request) {
	user, err := h.accounts.Me(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toKeysResponse(user))
}

type wrappedIdentityResponse struct {
	PublicKey                 string `json:"public_key"`
	RecoveryWrappedPrivateKey string `json:"recovery_wrapped_private_key"`
}

func (h *Handler) GetRecoveryKey(w http.ResponseWriter, r *http.Request) {
	user, err := h.accounts.Me(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	if err == nil && (len(user.PublicKey) == 0 || len(user.RecoveryWrappedPrivateKey) == 0) {
		err = domain.ErrNotFound
	}
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, wrappedIdentityResponse{
		PublicKey:                 *httpx.EncodeBase64(user.PublicKey),
		RecoveryWrappedPrivateKey: *httpx.EncodeBase64(user.RecoveryWrappedPrivateKey),
	})
}

func (h *Handler) SetupKeys(w http.ResponseWriter, r *http.Request) {
	var req setupKeysRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	keys, err := tokenRequest{
		KDFSalt: req.KDFSalt, PublicKey: req.PublicKey,
		EncryptedPrivateKey: req.EncryptedPrivateKey, RecoveryWrappedPrivateKey: req.RecoveryWrappedPrivateKey,
	}.keyMaterial()
	if err != nil || keys == nil {
		handleAccountError(w, domain.ErrInvalidInput)
		return
	}
	user, err := h.accounts.SetupKeys(r.Context(), SetupKeysInput{
		UserID:          httpx.ClaimsFromContext(r.Context()).UserID,
		CurrentPassword: req.CurrentPassword,
		ClientIP:        middleware.ClientIPFrom(r),
		Password:        req.Password,
		OnlyIfMissing:   req.OnlyIfMissing,
		Keys:            *keys,
	})
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toKeysResponse(user))
}

func (h *Handler) SetRecoveryKey(w http.ResponseWriter, r *http.Request) {
	var req recoveryRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	wrapped, err := httpx.DecodeBase64(req.RecoveryWrappedPrivateKey)
	if err != nil {
		handleAccountError(w, domain.ErrInvalidInput)
		return
	}
	user, err := h.accounts.SetRecoveryKey(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, wrapped)
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toKeysResponse(user))
}

func (h *Handler) ReplaceRecoveryKey(w http.ResponseWriter, r *http.Request) {
	var req replaceRecoveryKeyRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	wrapped, err := httpx.DecodeBase64(req.RecoveryWrappedPrivateKey)
	if err != nil {
		handleAccountError(w, domain.ErrInvalidInput)
		return
	}
	user, err := h.accounts.ReplaceRecoveryKey(r.Context(), ReplaceRecoveryKeyInput{
		UserID: httpx.ClaimsFromContext(r.Context()).UserID, CurrentPassword: req.CurrentPassword,
		ClientIP: middleware.ClientIPFrom(r), Wrapped: wrapped,
	})
	if err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toKeysResponse(user))
}
