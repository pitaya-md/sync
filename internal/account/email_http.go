package account

import (
	"net/http"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
	"github.com/pitaya-md/sync/internal/platform/pages"
)

func (h *Handler) RequestEmailChange(w http.ResponseWriter, r *http.Request) {
	var req requestEmailChangeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	applied, err := h.accounts.RequestEmailChange(r.Context(), RequestEmailChangeInput{
		UserID:   httpx.ClaimsFromContext(r.Context()).UserID,
		Password: req.Password,
		ClientIP: middleware.ClientIPFrom(r),
		NewEmail: req.NewEmail,
	})
	if err != nil {
		handleAccountError(w, err)
		return
	}
	if applied {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "changed"})
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "confirmation_sent"})
}

func (h *Handler) SendEmailVerification(w http.ResponseWriter, r *http.Request) {
	if err := h.accounts.SendEmailVerification(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID); err != nil {
		handleAccountError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "verification_sent"})
}

func (h *Handler) VerifyEmailPage(w http.ResponseWriter, r *http.Request) {
	h.confirmPage(w, r, domain.UserTokenEmailVerify, "verify", "/account/v1/email/verify")
}

func (h *Handler) ConfirmEmailChangePage(w http.ResponseWriter, r *http.Request) {
	h.confirmPage(w, r, domain.UserTokenEmailChange, "change", "/account/v1/email/confirm-change")
}

func (h *Handler) confirmPage(w http.ResponseWriter, r *http.Request, kind domain.UserTokenKind, prefix string, action string) {
	token := r.URL.Query().Get("token")
	if err := h.accounts.TokenUsable(r.Context(), kind, token); err != nil {
		h.renderTokenFailure(w, r, err, "")
		return
	}
	locale := pages.Locale(r)
	pages.Render(w, http.StatusOK, pages.Data{
		Lang:    locale,
		Icon:    "mail",
		Title:   pages.Text(locale, prefix+".title"),
		Message: pages.Text(locale, prefix+".message"),
		Token:   token,
		Actions: []pages.Action{{Label: pages.Text(locale, prefix+".button"), Post: action, Style: "primary"}},
	})
}

func (h *Handler) VerifyEmail(w http.ResponseWriter, r *http.Request) {
	req, isJSON := readTokenRequest(r)
	user, err := h.accounts.VerifyEmail(r.Context(), req.Token)
	h.respondTokenAction(w, r, isJSON, err, "", func(locale string) pages.Data {
		return pages.Data{
			Icon:    "mail",
			Title:   pages.Text(locale, "verify.done.title"),
			Message: pages.Textf(locale, "verify.done", user.Email),
			Actions: []pages.Action{pages.OpenPitaya(locale)},
		}
	})
}

func (h *Handler) ConfirmEmailChange(w http.ResponseWriter, r *http.Request) {
	req, isJSON := readTokenRequest(r)
	user, err := h.accounts.ConfirmEmailChange(r.Context(), req.Token)
	h.respondTokenAction(w, r, isJSON, err, "change.taken", func(locale string) pages.Data {
		return pages.Data{
			Icon:    "mail",
			Title:   pages.Text(locale, "change.done.title"),
			Message: pages.Textf(locale, "change.done", user.Email),
			Actions: []pages.Action{pages.OpenPitaya(locale)},
		}
	})
}
