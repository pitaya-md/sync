package server_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeGitHub struct {
	*httptest.Server
	challenge string
	account   map[string]any
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	github := &fakeGitHub{account: map[string]any{"id": 7, "login": "Lia-Dev"}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		proof := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.FormValue("client_secret") != "app-secret" || r.FormValue("code") != "good" || base64.RawURLEncoding.EncodeToString(proof[:]) != github.challenge {
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "short-lived"})
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer short-lived" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(github.account)
	})
	github.Server = httptest.NewServer(mux)
	t.Cleanup(github.Close)
	return github
}

func newProfileStack(t *testing.T) (*stackClient, *fakeGitHub) {
	t.Helper()
	github := newFakeGitHub(t)
	return newProtectedStack(t, map[string]string{
		"PITAYA_PROTECTION": "off", "PITAYA_SERVER_PUBLIC_URL": "https://sync.example.com", "PITAYA_SERVER_SITE_URL": siteOrigin,
		"PITAYA_GITHUB_CLIENT_ID": "app-id", "PITAYA_GITHUB_CLIENT_SECRET": "app-secret",
		"PITAYA_GITHUB_URL": github.URL, "PITAYA_GITHUB_API_URL": github.URL,
	}), github
}

func (g *fakeGitHub) start(t *testing.T, c *stackClient, page map[string]string) string {
	t.Helper()
	rec := c.do(http.MethodPost, "/account/web/github/start", nil, from(siteOrigin, page))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	address, err := url.Parse(decodeBody[map[string]string](t, rec)["url"])
	require.NoError(t, err)
	assert.Equal(t, siteOrigin+"/account/github", address.Query().Get("redirect_uri"))
	g.challenge = address.Query().Get("code_challenge")
	return address.Query().Get("state")
}

func connectGitHub(c *stackClient, page map[string]string, state, code string) *httptest.ResponseRecorder {
	return c.json(http.MethodPost, "/account/web/github", map[string]string{"state": state, "code": code}, from(siteOrigin, page))
}

func TestProfileIsPublicOnlyWhileThePersonWantsIt(t *testing.T) {
	c, github := newProfileStack(t)
	c.session("lia@example.com")
	page := signInToPage(t, c, "lia@example.com", "password123")
	save := func(enabled bool, site string) *httptest.ResponseRecorder {
		return c.json(http.MethodPut, "/account/web/profile", map[string]any{"enabled": enabled, "bio": " Makes\nthemes ", "site": site}, from(siteOrigin, page))
	}
	public := func() *httptest.ResponseRecorder { return c.do(http.MethodGet, "/profiles/v1/lia-dev", nil, nil) }

	early := save(true, "")
	assert.Equal(t, http.StatusConflict, early.Code)
	assert.Contains(t, early.Body.String(), "github_required")
	connected := connectGitHub(c, page, github.start(t, c, page), "good")
	require.Equal(t, http.StatusOK, connected.Code, connected.Body.String())
	assert.Equal(t, http.StatusNotFound, public().Code)

	for _, site := range []string{"javascript:alert(1)", "http://lia.dev", "https://a@lia.dev", "//lia.dev", "https://localhost"} {
		assert.Equal(t, http.StatusBadRequest, save(true, site).Code, site)
	}
	require.Equal(t, http.StatusOK, save(true, "https://lia.dev").Code)
	shown := public()
	require.Equal(t, http.StatusOK, shown.Code, shown.Body.String())
	assert.Equal(t, "public, max-age=300", shown.Header().Get("Cache-Control"))
	body := decodeBody[map[string]any](t, shown)
	assert.NotEmpty(t, body["name"])
	delete(body, "name")
	assert.Equal(t, map[string]any{"github_id": float64(7), "login": "Lia-Dev", "bio": "Makes themes", "site": "https://lia.dev"}, body)

	require.Equal(t, http.StatusOK, save(false, "").Code)
	assert.Equal(t, http.StatusNotFound, public().Code)
	require.Equal(t, http.StatusOK, save(true, "").Code)
	require.Equal(t, http.StatusNoContent, c.do(http.MethodDelete, "/account/web/github", nil, from(siteOrigin, page)).Code)
	assert.Equal(t, http.StatusNotFound, public().Code)
}

func TestGitHubConnectsOnlyTheSessionThatAsked(t *testing.T) {
	c, github := newProfileStack(t)
	c.session("lia@example.com")
	c.session("ana@example.com")
	lia := signInToPage(t, c, "lia@example.com", "password123")
	ana := signInToPage(t, c, "ana@example.com", "password123")

	state := github.start(t, c, lia)
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"other session": connectGitHub(c, ana, state, "good"), "wrong state": connectGitHub(c, lia, state+"A", "good"), "wrong code": connectGitHub(c, lia, state, "bad"),
	} {
		assert.Equal(t, http.StatusBadRequest, rec.Code, name)
		assert.Contains(t, rec.Body.String(), "github_refused", name)
	}
	require.Equal(t, http.StatusOK, connectGitHub(c, lia, state, "good").Code)

	taken := connectGitHub(c, ana, github.start(t, c, ana), "good")
	assert.Equal(t, http.StatusConflict, taken.Code)
	assert.Contains(t, taken.Body.String(), "github_in_use")

	github.account["id"] = 8
	other := connectGitHub(c, lia, github.start(t, c, lia), "good")
	assert.Equal(t, http.StatusConflict, other.Code)
	assert.Contains(t, other.Body.String(), "github_connected")
}

func TestPublicPictureKeepsTheAccountPrivate(t *testing.T) {
	c, github := newProfileStack(t)
	c.session("lia@example.com")
	page := signInToPage(t, c, "lia@example.com", "password123")
	require.Equal(t, http.StatusOK, connectGitHub(c, page, github.start(t, c, page), "good").Code)
	headers := from(siteOrigin, page)
	headers["Content-Type"] = "image/png"
	require.Equal(t, http.StatusOK, c.do(http.MethodPut, "/account/web/me/avatar", bytes.NewReader(teamPNG(t)), headers).Code)
	save := func(enabled bool) {
		require.Equal(t, http.StatusOK, c.json(http.MethodPut, "/account/web/profile", map[string]any{"enabled": enabled}, from(siteOrigin, page)).Code)
	}
	save(true)
	picture := decodeBody[map[string]any](t, c.do(http.MethodGet, "/profiles/v1/Lia-Dev", nil, nil))["avatar_url"].(string)
	assert.NotContains(t, picture, page["X-Account-ID"])
	assert.Equal(t, http.StatusOK, c.do(http.MethodGet, picture, nil, nil).Code)
	save(false)
	assert.Equal(t, http.StatusNotFound, c.do(http.MethodGet, picture, nil, nil).Code)
}
