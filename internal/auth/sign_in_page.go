package auth

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/pages"
	"github.com/rs/zerolog/log"
)

const maxDeviceNameLength = 64

type RegistrationStatus func(ctx context.Context) (firstAccount, available bool, err error)

type SignInPageDeps struct {
	Host          string
	PasswordReset bool
	EmailCode     bool
	Registration  RegistrationStatus
}

type SignInPage struct {
	host          string
	passwordReset bool
	emailCode     bool
	registration  RegistrationStatus
}

func NewSignInPage(d SignInPageDeps) *SignInPage {
	return &SignInPage{host: d.Host, passwordReset: d.PasswordReset, emailCode: d.EmailCode, registration: d.Registration}
}

func (p *SignInPage) Show(w http.ResponseWriter, r *http.Request) {
	locale := pages.Locale(r)
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		pages.InvalidSignIn(w, locale)
		return
	}
	if requested := query.Get("lang"); pages.SupportedLocale(requested) {
		locale = requested
	}
	if !validSignInQuery(query) {
		pages.InvalidSignIn(w, locale)
		return
	}
	firstAccount, available, err := p.registration(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("sign-in page: registration status failed")
		pages.Error(w, r)
		return
	}
	pages.RenderSignIn(w, pages.SignIn{
		Lang:          locale,
		Host:          p.host,
		DeviceName:    strings.TrimSpace(query.Get("device_name")),
		Request:       signInRequest(query),
		Register:      query.Get("mode") == "register",
		FirstAccount:  firstAccount,
		Registration:  available,
		PasswordReset: p.passwordReset,
		EmailCode:     p.emailCode,
	})
}

func signInRequest(query url.Values) domain.SignInRequest {
	return domain.SignInRequest{
		RedirectURI:         query.Get("redirect_uri"),
		CodeChallenge:       query.Get("code_challenge"),
		CodeChallengeMethod: query.Get("code_challenge_method"),
		State:               query.Get("state"),
	}
}

func validSignInQuery(query url.Values) bool {
	for _, values := range query {
		if len(values) != 1 {
			return false
		}
	}
	mode, lang, device := query.Get("mode"), query.Get("lang"), query.Get("device_name")
	return signInRequest(query).Valid() &&
		(mode == "" || mode == "sign_in" || mode == "register") &&
		(lang == "" || pages.SupportedLocale(lang)) &&
		utf8.ValidString(device) && utf8.RuneCountInString(device) <= maxDeviceNameLength &&
		!strings.ContainsFunc(device, func(c rune) bool { return unicode.Is(unicode.C, c) })
}
