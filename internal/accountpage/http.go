package accountpage

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
	"github.com/pitaya-md/sync/internal/platform/pages"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/pitaya-md/sync/internal/platform/validate"
	"github.com/rs/zerolog/log"
)

const (
	secureCookie = "__Host-pitaya_account"
	plainCookie  = "pitaya_account"

	shownAccountHeader = "X-Account-ID"
)

type RegistrationStatus func(ctx context.Context) (firstAccount, available bool, err error)

type HandlerDeps struct {
	Service      *Service
	PublicURL    string
	SiteURL      domain.SiteURL
	WriteError   func(w http.ResponseWriter, r *http.Request, operation string, err error)
	Page         pages.Account
	Registration RegistrationStatus
}

type Handler struct {
	service      *Service
	secure       bool
	page         pages.Account
	registration RegistrationStatus
	siteURL      domain.SiteURL
	ownPage      *http.CrossOriginProtection
	withSite     *http.CrossOriginProtection
	writeError   func(w http.ResponseWriter, r *http.Request, operation string, err error)
}

func NewHandler(d HandlerDeps) *Handler {
	h := &Handler{service: d.Service, siteURL: d.SiteURL, ownPage: http.NewCrossOriginProtection(), withSite: http.NewCrossOriginProtection(), writeError: d.WriteError, page: d.Page, registration: d.Registration}
	if public, err := url.Parse(d.PublicURL); err == nil && public.Host != "" {
		h.secure = public.Scheme == "https"
		for _, origins := range []*http.CrossOriginProtection{h.ownPage, h.withSite} {
			_ = origins.AddTrustedOrigin(public.Scheme + "://" + public.Host)
		}
	}
	if h.siteURL != "" {
		_ = h.withSite.AddTrustedOrigin(string(h.siteURL))
	}
	return h
}

type linkResponse struct {
	Code      string `json:"code"`
	ExpiresIn int    `json:"expires_in"`
}

type signInRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Remember bool   `json:"remember,omitempty"`
}

type openLinkRequest struct {
	Code           string `json:"code"`
	ReplaceAccount bool   `json:"replace_account"`
}

type sessionResponse struct {
	Email     string `json:"email"`
	ExpiresAt string `json:"expires_at"`
	FromApp   bool   `json:"from_app"`
}

type openSessionResponse struct {
	ID        string `json:"id"`
	Browser   string `json:"browser"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	IsCurrent bool   `json:"is_current"`
}

type otherAccountResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
	Email string `json:"email"`
}

func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	page := h.page
	page.Lang = pages.Locale(r)
	if requested := r.URL.Query().Get("lang"); pages.SupportedLocale(requested) {
		page.Lang = requested
	}
	if address := r.URL.Query().Get("return_to"); h.siteURL.Owns(address) {
		page.ReturnTo = address
	}
	var err error
	if page.FirstAccount, page.Registration, err = h.registration(r.Context()); err != nil {
		log.Error().Err(err).Msg("account page: registration status failed")
		pages.Error(w, r)
		return
	}
	pages.RenderAccount(w, page)
}

func (h *Handler) CreateLink(w http.ResponseWriter, r *http.Request) {
	code, err := h.service.CreateLink(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, httpx.DeviceID(r.Context()))
	if err != nil {
		h.writeError(w, r, "account_page_link", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, linkResponse{Code: code, ExpiresIn: int(domain.AccountPageLinkTTL.Seconds())})
}

func (h *Handler) SignIn(w http.ResponseWriter, r *http.Request) {
	var req signInRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if !validate.Email(req.Email) {
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, "invalid email", "invalid_input")
		return
	}
	token, err := h.service.SignIn(r.Context(), SignInInput{
		Email: req.Email, Password: req.Password, ClientIP: middleware.ClientIPFrom(r), CurrentToken: h.token(r),
		Remember: req.Remember, Browser: browserName(r.UserAgent()),
	})
	h.finishSignIn(w, r, "account_page_sign_in", token, err)
}

func (h *Handler) OpenLink(w http.ResponseWriter, r *http.Request) {
	var req openLinkRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	token, err := h.service.OpenLink(r.Context(), OpenLinkInput{
		Code: req.Code, Browser: browserName(r.UserAgent()), CurrentToken: h.token(r), ReplaceAccount: req.ReplaceAccount,
	})
	var other *OtherAccountError
	if errors.As(err, &other) {
		writeOtherAccount(w, other.Email)
		return
	}
	h.finishSignIn(w, r, "account_page_open", token, err)
}

func (h *Handler) finishSignIn(w http.ResponseWriter, r *http.Request, operation, token string, err error) {
	if err != nil {
		h.writeError(w, r, operation, err)
		return
	}
	session, err := h.service.Current(r.Context(), token)
	if err != nil {
		h.writeError(w, r, operation, err)
		return
	}
	telemetry.AuthAttempt(r.Context(), operation, "ok")
	h.setCookie(w, token, int(time.Until(session.ExpiresAt).Round(time.Second).Seconds()))
	httpx.WriteJSON(w, http.StatusOK, newSessionResponse(session))
}

func (h *Handler) Session(w http.ResponseWriter, r *http.Request) {
	session, err := h.service.Current(r.Context(), h.token(r))
	if err != nil {
		h.writeSessionError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, newSessionResponse(session))
}

func (h *Handler) SignOut(w http.ResponseWriter, r *http.Request) {
	if err := h.service.SignOut(r.Context(), h.token(r)); err != nil {
		httpx.WriteInternalError(w)
		return
	}
	h.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := h.service.Sessions(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	if err != nil {
		httpx.WriteInternalError(w)
		return
	}
	current := httpx.AccountSessionHash(r.Context())
	response := make([]openSessionResponse, 0, len(sessions))
	for _, session := range sessions {
		response = append(response, openSessionResponse{
			ID: session.ID.String(), Browser: session.Browser, IsCurrent: session.TokenHash == current,
			CreatedAt: session.CreatedAt.UTC().Format(time.RFC3339), ExpiresAt: session.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) EndSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "sessionID"))
	if err != nil {
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, "invalid session id", "invalid_input")
		return
	}
	if err := h.service.EndSession(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, id); err != nil {
		h.writeError(w, r, "account_page_end_session", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) SameOrigin(next http.Handler) http.Handler {
	return only(h.ownPage, next)
}

func (h *Handler) SameOriginOrSite(next http.Handler) http.Handler {
	return only(h.withSite, next)
}

func (h *Handler) SiteCORS() func(http.Handler) http.Handler {
	if h.siteURL == "" {
		return func(next http.Handler) http.Handler { return next }
	}
	return cors.Handler(cors.Options{
		AllowedOrigins:   []string{string(h.siteURL)},
		AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
		AllowedHeaders:   []string{"Content-Type", shownAccountHeader},
		AllowCredentials: true,
		MaxAge:           7200,
	})
}

func only(origins *http.CrossOriginProtection, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asWrite := r.WithContext(r.Context())
		asWrite.Method = http.MethodPost
		if origins.Check(asWrite) != nil {
			httpx.WriteErrorWithCode(w, http.StatusForbidden, "only the account page may use this address", "cross_origin")
			return
		}
		next.ServeHTTP(w, r)
	})
}

var (
	JSONOnly  = accept("application/json")
	ImageOnly = accept("image/jpeg", "image/png", "image/gif", "image/webp")
)

func accept(types ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || !slices.Contains(types, mediaType) {
				httpx.WriteErrorWithCode(w, http.StatusUnsupportedMediaType, "send "+strings.Join(types, ", "), "unsupported_media_type")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (h *Handler) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := h.service.Current(r.Context(), h.token(r))
		if err != nil {
			h.writeSessionError(w, err)
			return
		}
		shown := r.Header.Get(shownAccountHeader)
		if shown != session.UserID.String() && (shown != "" || r.Method != http.MethodGet) {
			writeOtherAccount(w, session.Email)
			return
		}
		next.ServeHTTP(w, r.WithContext(httpx.WithAccountSession(r.Context(), session)))
	})
}

func (h *Handler) RequireRecentSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session, err := h.service.Current(r.Context(), h.token(r))
		if err != nil {
			h.writeSessionError(w, err)
			return
		}
		if !session.Recent(time.Now()) {
			httpx.WriteJSON(w, http.StatusUnauthorized, otherAccountResponse{
				Error: "sign in again to go on", Code: "session_not_recent", Email: session.Email,
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeOtherAccount(w http.ResponseWriter, email string) {
	err := &OtherAccountError{Email: email}
	httpx.WriteJSON(w, http.StatusConflict, otherAccountResponse{Error: err.Error(), Code: "other_account", Email: email})
}

func (h *Handler) writeSessionError(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		h.setCookie(w, "", -1)
		httpx.WriteErrorWithCode(w, http.StatusUnauthorized, "sign in to your account", "session_expired")
		return
	}
	httpx.WriteInternalError(w)
}

func (h *Handler) cookieName() string {
	if h.secure {
		return secureCookie
	}
	return plainCookie
}

func (h *Handler) token(r *http.Request) string {
	cookie, err := r.Cookie(h.cookieName())
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (h *Handler) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: h.cookieName(), Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode,
	})
}

func newSessionResponse(session *domain.AccountSession) sessionResponse {
	return sessionResponse{
		Email: session.Email, ExpiresAt: session.ExpiresAt.UTC().Format(time.RFC3339), FromApp: session.FromApp(),
	}
}
