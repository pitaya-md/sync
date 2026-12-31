package account

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/pages"
	"github.com/rs/zerolog/log"
)

type Handler struct {
	accounts *Service
}

func NewHandler(accounts *Service) *Handler {
	return &Handler{accounts: accounts}
}

type AccountResponse struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"display_name"`
	Locale        string `json:"locale"`
	AvatarURL     string `json:"avatar_url,omitempty"`
	EmailVerified bool   `json:"email_verified"`
	HasPublicKey  bool   `json:"has_public_key"`
	InstanceAdmin bool   `json:"is_instance_admin"`
	CreatedAt     string `json:"created_at"`
}

func ToAccountResponse(user *domain.User) AccountResponse {
	return AccountResponse{
		ID:            user.ID.String(),
		Email:         user.Email,
		DisplayName:   user.DisplayName,
		Locale:        user.Locale,
		AvatarURL:     user.AvatarURL(),
		EmailVerified: user.EmailVerifiedAt != nil,
		HasPublicKey:  len(user.PublicKey) > 0,
		InstanceAdmin: user.IsInstanceAdmin,
		CreatedAt:     user.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type updateProfileRequest struct {
	DisplayName *string `json:"display_name"`
	Locale      *string `json:"locale"`
}

type changePasswordRequest struct {
	CurrentPassword     string  `json:"current_password"`
	NewPassword         string  `json:"new_password"`
	KDFSalt             *string `json:"kdf_salt"`
	EncryptedPrivateKey *string `json:"encrypted_private_key"`
}

type requestEmailChangeRequest struct {
	Password string `json:"password"`
	NewEmail string `json:"new_email"`
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type tokenRequest struct {
	Token                     string  `json:"token"`
	Password                  string  `json:"password"`
	KDFSalt                   *string `json:"kdf_salt"`
	PublicKey                 *string `json:"public_key"`
	EncryptedPrivateKey       *string `json:"encrypted_private_key"`
	RecoveryWrappedPrivateKey *string `json:"recovery_wrapped_private_key"`
}

func (req tokenRequest) keyMaterial() (*KeyMaterial, error) {
	if req.KDFSalt == nil && req.PublicKey == nil && req.EncryptedPrivateKey == nil && req.RecoveryWrappedPrivateKey == nil {
		return nil, nil
	}
	keys := &KeyMaterial{}
	for _, field := range []struct {
		src *string
		dst *[]byte
	}{
		{req.KDFSalt, &keys.KDFSalt},
		{req.PublicKey, &keys.PublicKey},
		{req.EncryptedPrivateKey, &keys.EncryptedPrivateKey},
		{req.RecoveryWrappedPrivateKey, &keys.RecoveryWrappedPrivateKey},
	} {
		decoded, err := httpx.DecodeOptionalBase64(field.src)
		if err != nil {
			return nil, domain.ErrInvalidInput
		}
		*field.dst = decoded
	}
	return keys, nil
}

func readTokenRequest(r *http.Request) (tokenRequest, bool) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var req tokenRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		return req, true
	}
	if err := r.ParseForm(); err != nil {
		return tokenRequest{}, false
	}
	salt := r.PostForm.Get("kdf_salt")
	req := tokenRequest{Token: r.PostForm.Get("token"), Password: r.PostForm.Get("password")}
	if salt != "" {
		req.KDFSalt = &salt
	}
	return req, false
}

type resetPrepareRequest struct {
	Token string `json:"token"`
}

type resetPrepareResponse struct {
	Email                     string  `json:"email"`
	HasIdentity               bool    `json:"has_identity"`
	PublicKey                 *string `json:"public_key"`
	RecoveryWrappedPrivateKey *string `json:"recovery_wrapped_private_key"`
}

func (h *Handler) respondTokenAction(w http.ResponseWriter, r *http.Request, isJSON bool, err error, conflictKey string, done func(locale string) pages.Data) {
	if isJSON {
		if err != nil {
			handleAccountError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	if err != nil {
		h.renderTokenFailure(w, r, err, conflictKey)
		return
	}
	locale := pages.Locale(r)
	data := done(locale)
	data.Lang = locale
	if data.Tone == "" {
		data.Tone = "ok"
	}
	pages.Render(w, http.StatusOK, data)
}

func (h *Handler) renderTokenFailure(w http.ResponseWriter, r *http.Request, err error, conflictKey string) {
	locale := pages.Locale(r)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		pages.Render(w, http.StatusGone, pages.Data{
			Lang:    locale,
			Icon:    "clock",
			Tone:    "warn",
			Title:   pages.Text(locale, "expired.title"),
			Message: pages.Text(locale, "expired.app"),
			Actions: []pages.Action{pages.OpenPitaya(locale)},
		})
	case errors.Is(err, domain.ErrAlreadyExists) && conflictKey != "":
		pages.Render(w, http.StatusConflict, pages.Data{
			Lang:    locale,
			Icon:    "x",
			Tone:    "warn",
			Title:   pages.Text(locale, "change.title"),
			Message: pages.Text(locale, conflictKey),
		})
	default:
		log.Error().Err(err).Msg("account token action failed")
		pages.Error(w, r)
	}
}

type setupKeysRequest struct {
	OnlyIfMissing             bool    `json:"only_if_missing,omitempty"`
	CurrentPassword           string  `json:"current_password"`
	Password                  string  `json:"password"`
	KDFSalt                   *string `json:"kdf_salt"`
	PublicKey                 *string `json:"public_key"`
	EncryptedPrivateKey       *string `json:"encrypted_private_key"`
	RecoveryWrappedPrivateKey *string `json:"recovery_wrapped_private_key"`
}

type replaceRecoveryKeyRequest struct {
	CurrentPassword           string `json:"current_password"`
	RecoveryWrappedPrivateKey string `json:"recovery_wrapped_private_key"`
}

type recoveryRequest struct {
	RecoveryWrappedPrivateKey string `json:"recovery_wrapped_private_key"`
}

func handleAccountError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrKeysExist):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "account keys already exist", "keys_exist")
	case errors.Is(err, domain.ErrKeysNotSetUp):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "account keys are not set up", "keys_not_set_up")
	case errors.Is(err, domain.ErrResetCodeInvalid):
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, "reset code is invalid", "reset_code_invalid")
	case errors.Is(err, domain.ErrInvalidInput):
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, "invalid input", "invalid_input")
	case errors.Is(err, domain.ErrInvalidCredentials):
		httpx.WriteErrorWithCode(w, http.StatusUnauthorized, "invalid credentials", "invalid_credentials")
	case errors.Is(err, domain.ErrAlreadyExists):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "email already in use", "email_taken")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteErrorWithCode(w, http.StatusNotFound, "not found", "not_found")
	case errors.Is(err, domain.ErrFileTooLarge):
		httpx.WriteErrorWithCode(w, http.StatusRequestEntityTooLarge, "file too large", "file_too_large")
	default:
		if httpx.WriteDomainError(w, err) {
			return
		}
		log.Error().Err(err).Msg("account request failed")
		httpx.WriteInternalError(w)
	}
}
