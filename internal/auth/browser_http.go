package auth

import (
	"net/http"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/pitaya-md/sync/internal/platform/validate"
)

type authorizeRequest struct {
	Email               string `json:"email"`
	Password            string `json:"password"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	State               string `json:"state"`
}

type authorizeResponse struct {
	Code        string `json:"code"`
	RedirectURL string `json:"redirect_url"`
	ExpiresIn   int    `json:"expires_in"`
}

func (h *Handler) Authorize(w http.ResponseWriter, r *http.Request) {
	var req authorizeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if !validate.Email(req.Email) {
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, "invalid email", "invalid_input")
		return
	}
	output, err := h.auth.Authorize(r.Context(), AuthorizeInput{
		Email:    req.Email,
		Password: req.Password,
		ClientIP: middleware.ClientIPFrom(r),
		Request: domain.SignInRequest{
			RedirectURI:         req.RedirectURI,
			CodeChallenge:       req.CodeChallenge,
			CodeChallengeMethod: req.CodeChallengeMethod,
			State:               req.State,
		},
	})
	if err != nil {
		WriteError(w, r, "authorize", err)
		return
	}
	telemetry.AuthAttempt(r.Context(), "authorize", "ok")
	httpx.WriteJSON(w, http.StatusOK, authorizeResponse{
		Code:        output.Code,
		RedirectURL: output.RedirectURL,
		ExpiresIn:   int(domain.AuthCodeTTL.Seconds()),
	})
}

type exchangeRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
	RedirectURI  string `json:"redirect_uri"`
	DeviceID     string `json:"device_id"`
	DeviceName   string `json:"device_name"`
	DeviceType   string `json:"device_type"`
}

func (h *Handler) Exchange(w http.ResponseWriter, r *http.Request) {
	var req exchangeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	device, ok := parseDevice(w, req.DeviceID, req.DeviceName, req.DeviceType)
	if !ok {
		return
	}
	output, err := h.auth.Exchange(r.Context(), ExchangeInput{
		Code:         req.Code,
		CodeVerifier: req.CodeVerifier,
		RedirectURI:  req.RedirectURI,
		Device:       device,
	})
	if err != nil {
		WriteError(w, r, "code_exchange", err)
		return
	}
	telemetry.AuthAttempt(r.Context(), "code_exchange", "ok")
	httpx.WriteJSON(w, http.StatusOK, newLoginResponse(output))
}

type identityRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
	RedirectURI  string `json:"redirect_uri"`
}

type identityResponse struct {
	UserID        string `json:"user_id"`
	DisplayName   string `json:"display_name"`
	AvatarURL     string `json:"avatar_url"`
	EmailVerified bool   `json:"email_verified"`
}

func (h *Handler) Identify(w http.ResponseWriter, r *http.Request) {
	var req identityRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	user, err := h.auth.Identify(r.Context(), IdentifyInput(req))
	if err != nil {
		WriteError(w, r, "identity", err)
		return
	}
	telemetry.AuthAttempt(r.Context(), "identity", "ok")
	httpx.WriteJSON(w, http.StatusOK, identityResponse{
		UserID:        user.ID.String(),
		DisplayName:   user.DisplayName,
		AvatarURL:     user.AvatarURL(),
		EmailVerified: user.EmailVerifiedAt != nil,
	})
}
