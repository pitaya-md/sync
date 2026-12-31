package server_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const signInRedirect = "http://127.0.0.1:51123/signed-in"

var signInVerifier = strings.Repeat("verifier-", 6)

func authorizeBody(email, password string) map[string]string {
	challenge := sha256.Sum256([]byte(signInVerifier))
	return map[string]string{
		"email": email, "password": password, "redirect_uri": signInRedirect, "code_challenge_method": "S256",
		"code_challenge": base64.RawURLEncoding.EncodeToString(challenge[:]), "state": "state-0123456789",
	}
}

func signInCode(t *testing.T, c *stackClient, email, password string) string {
	t.Helper()
	rec := c.json(http.MethodPost, "/auth/v1/authorize", authorizeBody(email, password), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := decodeBody[map[string]any](t, rec)
	code := body["code"].(string)
	assert.Equal(t, signInRedirect+"?code="+code+"&state=state-0123456789", body["redirect_url"])
	assert.EqualValues(t, 120, body["expires_in"])
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	return code
}

func exchangeBody(code string) map[string]string {
	return map[string]string{
		"code": code, "code_verifier": signInVerifier, "redirect_uri": signInRedirect,
		"device_id": uuid.NewString(), "device_name": "Laptop", "device_type": "linux",
	}
}

func TestSignInCodeOpensTheSameSessionAsLoginAndStaysOutOfLogs(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	c.session("lia@example.com")
	var logs bytes.Buffer
	previous := log.Logger
	log.Logger = zerolog.New(&logs)
	t.Cleanup(func() { log.Logger = previous })

	code := signInCode(t, c, "lia@example.com", "password123")
	request := exchangeBody(code)
	rec := c.json(http.MethodPost, "/auth/v1/token", request, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	exchanged := decodeBody[map[string]any](t, rec)
	rec = c.json(http.MethodPost, "/auth/v1/login", map[string]string{
		"email": "lia@example.com", "password": "password123", "device_id": request["device_id"], "device_name": "Laptop", "device_type": "linux",
	}, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	loggedIn := decodeBody[map[string]any](t, rec)
	accessToken, refreshToken := exchanged["access_token"].(string), exchanged["refresh_token"].(string)
	for _, body := range []map[string]any{exchanged, loggedIn} {
		assert.NotEmpty(t, body["access_token"])
		assert.NotEmpty(t, body["refresh_token"])
		delete(body, "access_token")
		delete(body, "refresh_token")
	}
	assert.Equal(t, loggedIn, exchanged)

	rec = c.json(http.MethodPost, "/auth/v1/token", request, nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "code_invalid", decodeBody[map[string]any](t, rec)["code"])
	c.do(http.MethodGet, "/health/missing?code="+code+"&state=state-0123456789", nil, nil)

	assert.Contains(t, logs.String(), "/auth/v1/token")
	for _, private := range []string{code, signInVerifier, "state-0123456789", accessToken, refreshToken, "password123"} {
		assert.NotContains(t, logs.String(), private)
	}
}

func TestSignInCodeIsSpentByAWrongProof(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	c.session("lia@example.com")
	for field, wrong := range map[string]string{
		"code_verifier": strings.Repeat("x", 43),
		"redirect_uri":  "http://127.0.0.1:51124/signed-in",
	} {
		request := exchangeBody(signInCode(t, c, "lia@example.com", "password123"))
		right := request[field]
		request[field] = wrong
		for _, value := range []string{wrong, right} {
			request[field] = value
			rec := c.json(http.MethodPost, "/auth/v1/token", request, nil)
			assert.Equal(t, http.StatusBadRequest, rec.Code, field)
			assert.Equal(t, "code_invalid", decodeBody[map[string]any](t, rec)["code"], field)
		}
	}
}

func TestChangingThePasswordDropsSignInCodes(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	session := c.session("lia@example.com")
	request := exchangeBody(signInCode(t, c, "lia@example.com", "password123"))
	rec := c.json(http.MethodPut, "/account/v1/me/password", map[string]string{
		"current_password": "password123", "new_password": "password456", "kdf_salt": "AQEBAQEBAQEBAQEBAQEBAQ==",
	}, session)
	require.Less(t, rec.Code, 300, rec.Body.String())
	rec = c.json(http.MethodPost, "/auth/v1/token", request, nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "code_invalid", decodeBody[map[string]any](t, rec)["code"])
}

func TestAuthorizeSharesTheLoginLockout(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_PROTECTION_LOGIN_FAILURES_BEFORE_LOCKOUT": "2"})
	c.session("lia@example.com")
	rec := c.json(http.MethodPost, "/auth/v1/authorize", authorizeBody("lia@example.com", "wrong-password"), nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	c.json(http.MethodPost, "/auth/v1/login", map[string]string{
		"email": "lia@example.com", "password": "wrong-password", "device_id": uuid.NewString(), "device_name": "Laptop", "device_type": "linux",
	}, nil)
	rec = c.json(http.MethodPost, "/auth/v1/authorize", authorizeBody("lia@example.com", "password123"), nil)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "too_many_attempts", decodeBody[map[string]any](t, rec)["code"])
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
}

func TestWebsiteCodeGivesOnlyTheIdentity(t *testing.T) {
	const website = "https://pitaya.example/marketplace/signed-in"
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_AUTH_IDENTITY_REDIRECTS": website})
	c.session("lia@example.com")
	codeFor := func(redirect string) string {
		body := authorizeBody("lia@example.com", "password123")
		body["redirect_uri"] = redirect
		rec := c.json(http.MethodPost, "/auth/v1/authorize", body, nil)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		return decodeBody[map[string]any](t, rec)["code"].(string)
	}
	identify := func(code, redirect string) (int, map[string]any) {
		rec := c.json(http.MethodPost, "/auth/v1/identity", map[string]string{
			"code": code, "code_verifier": signInVerifier, "redirect_uri": redirect,
		}, nil)
		return rec.Code, decodeBody[map[string]any](t, rec)
	}
	session := func(code, redirect string) (int, any) {
		body := exchangeBody(code)
		body["redirect_uri"] = redirect
		rec := c.json(http.MethodPost, "/auth/v1/token", body, nil)
		return rec.Code, decodeBody[map[string]any](t, rec)["code"]
	}

	code := codeFor(website)
	status, refusal := session(code, website)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_input", refusal)
	status, identity := identify(code, website)
	require.Equal(t, http.StatusOK, status)
	assert.NotEmpty(t, identity["user_id"])
	delete(identity, "user_id")
	assert.Equal(t, map[string]any{"display_name": "Test", "avatar_url": "", "email_verified": false}, identity)
	status, body := identify(code, website)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "code_invalid", body["code"])

	status, refusal = session(codeFor(website), signInRedirect)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "code_invalid", refusal)

	appCode := codeFor(signInRedirect)
	status, body = identify(appCode, signInRedirect)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "invalid_input", body["code"])
	status, body = identify(appCode, website)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "code_invalid", body["code"])

	other := authorizeBody("lia@example.com", "password123")
	other["redirect_uri"] = website + "/other"
	assert.Equal(t, http.StatusBadRequest, c.json(http.MethodPost, "/auth/v1/authorize", other, nil).Code)
}

func TestIdentityIsOffUnlessAWebsiteIsAllowed(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	rec := c.json(http.MethodPost, "/auth/v1/identity", map[string]string{
		"code": "code", "code_verifier": signInVerifier, "redirect_uri": signInRedirect,
	}, nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "feature_disabled", decodeBody[map[string]any](t, rec)["code"])
}
