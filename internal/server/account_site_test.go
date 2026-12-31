package server_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const siteOrigin = "https://example.com"

func newSiteStack(t *testing.T) *stackClient {
	t.Helper()
	return newProtectedStack(t, map[string]string{
		"PITAYA_PROTECTION": "off", "PITAYA_SERVER_PUBLIC_URL": "https://sync.example.com", "PITAYA_SERVER_SITE_URL": siteOrigin,
	})
}

func from(origin string, page map[string]string) map[string]string {
	headers := map[string]string{"Origin": origin, "Sec-Fetch-Site": "same-site"}
	for key, value := range page {
		headers[key] = value
	}
	return headers
}

func TestWebsiteUsesTheSessionButNeverTheCredentials(t *testing.T) {
	c := newSiteStack(t)
	c.session("site@example.com")
	page := signInToPage(t, c, "site@example.com", "password123")

	me := c.do(http.MethodGet, "/account/web/me", nil, from(siteOrigin, page))
	require.Equal(t, http.StatusOK, me.Code, me.Body.String())
	assert.Equal(t, siteOrigin, me.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "true", me.Header().Get("Access-Control-Allow-Credentials"))
	renamed := c.json(http.MethodPatch, "/account/web/me", map[string]string{"display_name": "Lia"}, from(siteOrigin, page))
	assert.Equal(t, http.StatusOK, renamed.Code, renamed.Body.String())

	for _, route := range [][2]string{
		{http.MethodPost, "/session"}, {http.MethodPost, "/session/link"}, {http.MethodPost, "/me/email"},
		{http.MethodPut, "/me/password"}, {http.MethodGet, "/me/keys"}, {http.MethodPut, "/me/recovery"},
		{http.MethodGet, "/me/deletion"}, {http.MethodPost, "/me/deletion"},
	} {
		rec := c.json(route[0], "/account/web"+route[1], map[string]string{}, from(siteOrigin, page))
		assert.Equal(t, http.StatusForbidden, rec.Code, route)
		assert.Contains(t, rec.Body.String(), "cross_origin", route)
	}

	for _, origin := range []string{"https://docs.example.com", "http://example.com", "https://example.com.evil.test", "null"} {
		rec := c.do(http.MethodGet, "/account/web/me", nil, from(origin, page))
		assert.Equal(t, http.StatusForbidden, rec.Code, origin)
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"), origin)
	}

	assert.Equal(t, http.StatusNoContent, c.do(http.MethodDelete, "/account/web/session", nil, from(siteOrigin, page)).Code)
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, page))
}

func TestOnlyTheWebsitePassesThePreflightOfTheAccount(t *testing.T) {
	c := newSiteStack(t)
	preflight := func(origin string) string {
		return c.do(http.MethodOptions, "/account/web/me", nil, map[string]string{
			"Origin": origin, "Access-Control-Request-Method": http.MethodPatch, "Access-Control-Request-Headers": "content-type,x-account-id",
		}).Header().Get("Access-Control-Allow-Origin")
	}
	assert.Equal(t, siteOrigin, preflight(siteOrigin))
	assert.Empty(t, preflight("https://docs.example.com"))
}

func TestAccountPageReturnsOnlyToTheWebsite(t *testing.T) {
	c := newSiteStack(t)
	shown := func(address string) string {
		return c.do(http.MethodGet, "/account?return_to="+url.QueryEscape(address), nil, nil).Body.String()
	}
	assert.Contains(t, shown(siteOrigin+"/pricing?dragon=1"), `data-return-to="https://example.com/pricing?dragon=1"`)
	for _, address := range []string{
		siteOrigin, "https://example.com.evil.test/", "https://example.com@evil.test/", "http://example.com/", "//example.com/", "/account", "javascript:alert(1)",
	} {
		assert.NotContains(t, shown(address), "data-return-to", address)
	}

	without := newAccountPageStack(t)
	assert.NotContains(t, without.do(http.MethodGet, "/account?return_to=/", nil, nil).Body.String(), "data-return-to")
}

func TestRememberedSessionsAreListedAndEnded(t *testing.T) {
	c := newSiteStack(t)
	app := c.session("lia@example.com")
	signIn := func(remember bool, cookie map[string]string) (map[string]string, *http.Cookie) {
		rec := c.json(http.MethodPost, "/account/web/session", map[string]any{"email": "lia@example.com", "password": "password123", "remember": remember}, cookie)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		cookieSet := sessionCookie(t, rec)
		return shownPage(t, c, cookieSet), cookieSet
	}
	const month = 30 * 24 * 60 * 60
	firefox := map[string]string{"User-Agent": "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"}
	first, cookie := signIn(true, firefox)
	assert.InDelta(t, month, cookie.MaxAge, 5)
	short, cookie := signIn(false, nil)
	assert.InDelta(t, 3600, cookie.MaxAge, 5)
	second, cookie := signIn(false, map[string]string{"Cookie": first["Cookie"]})
	assert.InDelta(t, month, cookie.MaxAge, 5)
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, first))

	open := decodeBody[[]map[string]any](t, c.do(http.MethodGet, "/account/web/sessions", nil, from(siteOrigin, second)))
	require.Len(t, open, 2)
	for _, session := range open {
		if session["is_current"] == true {
			continue
		}
		rec := c.do(http.MethodDelete, "/account/web/sessions/"+session["id"].(string), nil, from(siteOrigin, second))
		assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	}
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, short))
	assert.Equal(t, http.StatusOK, pageSessionStatus(c, second))

	c.session("bia@example.com")
	bia := signInToPage(t, c, "bia@example.com", "password123")
	rec := c.do(http.MethodDelete, "/account/web/sessions/"+open[0]["id"].(string), nil, bia)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	rec = c.json(http.MethodPut, "/account/v1/me/password", map[string]string{
		"current_password": "password123", "new_password": "another password", "kdf_salt": "AAAAAAAAAAAAAAAAAAAAAA==",
	}, app)
	require.Less(t, rec.Code, 300, rec.Body.String())
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, second))
}
