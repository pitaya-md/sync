package server_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func signInQuery(changes map[string]string) string {
	query := url.Values{
		"redirect_uri": {signInRedirect}, "code_challenge": {strings.Repeat("c", 43)},
		"code_challenge_method": {"S256"}, "state": {"state-0123456789"},
	}
	for key, value := range changes {
		query.Set(key, value)
	}
	return "/sign-in?" + query.Encode()
}

func TestSignInPageRefusesABadRequestWithoutAForm(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	bad := []string{"/sign-in", signInQuery(nil) + "&state=another-state-0123", signInQuery(nil) + "&x=%zz"}
	for key, value := range map[string]string{
		"redirect_uri": "https://example.com/signed-in", "code_challenge": "short", "code_challenge_method": "plain",
		"state": "short", "mode": "other", "lang": "xx", "device_name": strings.Repeat("a", 65),
	} {
		bad = append(bad, signInQuery(map[string]string{key: value}))
	}
	for _, path := range bad {
		rec := c.do(http.MethodGet, path, nil, nil)
		assert.Equal(t, http.StatusBadRequest, rec.Code, path)
		assert.Empty(t, rec.Header().Get("Location"), path)
		assert.NotContains(t, rec.Body.String(), `type="password"`, path)
		assert.NotContains(t, rec.Body.String(), "example.com", path)
	}
}

func TestSignInPageIsLockedDownAndFollowsRegistration(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_AUTH_REGISTRATION_MODE": "first-user"})
	rec := c.do(http.MethodGet, signInQuery(map[string]string{"device_name": `<b>"Lia"</b>`, "lang": "pt-BR"}), nil, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	page := rec.Body.String()
	assert.Contains(t, page, "A primeira conta cuida dele")
	assert.Contains(t, page, `data-view="sign-in" hidden>`)
	assert.Contains(t, page, "localhost:8080")
	assert.NotContains(t, page, "<b>\"Lia")
	assert.NotContains(t, page, "<script>")
	policy := rec.Header().Get("Content-Security-Policy")
	for _, rule := range []string{"default-src 'none'", "form-action 'none'", "frame-ancestors 'none'", "connect-src 'self'"} {
		assert.Contains(t, policy, rule)
	}
	assert.NotContains(t, policy, "unsafe-inline")
	assert.NotContains(t, policy, "'unsafe-eval'")
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Empty(t, rec.Header().Values("Set-Cookie"))

	c.session("first@example.com")
	page = c.do(http.MethodGet, signInQuery(map[string]string{"mode": "register"}), nil, nil).Body.String()
	assert.Contains(t, page, `data-view="closed"`)
	assert.NotContains(t, page, `data-view="register"`)
	assert.Contains(t, page, "doesn&#39;t send emails")

	page = c.do(http.MethodGet, signInQuery(map[string]string{"redirect_uri": "pitaya://sign-in"}), nil, nil).Body.String()
	assert.Contains(t, page, `data-return="pitaya://sign-in"`)

	wasm := c.do(http.MethodGet, "/assets/v1/sign-in/authkey.wasm", nil, nil)
	assert.Equal(t, http.StatusOK, wasm.Code)
	assert.Equal(t, "application/wasm", wasm.Header().Get("Content-Type"))
	worker := c.do(http.MethodGet, "/assets/v1/sign-in/worker.js", nil, nil)
	assert.Contains(t, worker.Header().Get("Content-Security-Policy"), "default-src 'none'")
}
