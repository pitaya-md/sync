package domain

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	AuthCodeTTL             = 2 * time.Minute
	AuthCodeChallengeMethod = "S256"
	AppSignInRedirect       = "pitaya://sign-in"

	minRedirectPort = 1024
	maxRedirectPort = 65535
)

var (
	loopbackRedirect  = regexp.MustCompile(`\Ahttp://(?:127\.0\.0\.1|\[::1\]):([1-9][0-9]{3,4})/signed-in\z`)
	codeChallengeForm = regexp.MustCompile(`\A[A-Za-z0-9_-]{43}\z`)
	codeVerifierForm  = regexp.MustCompile(`\A[A-Za-z0-9._~-]{43,128}\z`)
	signInStateForm   = regexp.MustCompile(`\A[A-Za-z0-9_-]{16,128}\z`)
)

type AuthCode struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	CodeHash      string
	CodeChallenge string
	RedirectURI   string
	ExpiresAt     time.Time
	UsedAt        *time.Time
}

func (c *AuthCode) Accepts(verifier, redirectURI string) bool {
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(challenge), []byte(c.CodeChallenge)) == 1 && redirectURI == c.RedirectURI
}

type SignInRequest struct {
	RedirectURI         string
	CodeChallenge       string
	CodeChallengeMethod string
	State               string
}

func (r SignInRequest) Valid(identity IdentityRedirects) bool {
	return (ValidSignInRedirect(r.RedirectURI) || identity.Allows(r.RedirectURI)) && r.CodeChallengeMethod == AuthCodeChallengeMethod &&
		codeChallengeForm.MatchString(r.CodeChallenge) && signInStateForm.MatchString(r.State)
}

func (r SignInRequest) RedirectWith(code string) string {
	return r.RedirectURI + "?code=" + code + "&state=" + r.State
}

type IdentityRedirects []string

func (a IdentityRedirects) Allows(uri string) bool {
	return slices.Contains(a, uri)
}

func ValidIdentityRedirect(uri string, allowLocal bool) bool {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.String() != uri || parsed.Hostname() == "" || parsed.Path == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(uri, "#") {
		return false
	}
	return parsed.Scheme == "https" || (allowLocal && parsed.Scheme == "http" && parsed.Hostname() == "localhost")
}

func ValidSignInRedirect(uri string) bool {
	if uri == AppSignInRedirect {
		return true
	}
	match := loopbackRedirect.FindStringSubmatch(uri)
	if match == nil {
		return false
	}
	port, err := strconv.Atoi(match[1])
	return err == nil && port >= minRedirectPort && port <= maxRedirectPort
}

func ValidCodeVerifier(verifier string) bool {
	return codeVerifierForm.MatchString(verifier)
}
