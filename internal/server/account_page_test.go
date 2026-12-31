package server_test

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const accountCookie = "__Host-pitaya_account"

func newAccountPageStack(t *testing.T) *stackClient {
	t.Helper()
	return newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_SERVER_PUBLIC_URL": "https://sync.example.com"})
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == accountCookie {
			return cookie
		}
	}
	require.Fail(t, "no session cookie", rec.Body.String())
	return nil
}

func withCookie(cookie *http.Cookie) map[string]string {
	return map[string]string{"Cookie": cookie.Name + "=" + cookie.Value}
}

func shownPage(t *testing.T, c *stackClient, cookie *http.Cookie) map[string]string {
	t.Helper()
	page := withCookie(cookie)
	page["X-Account-ID"] = decodeBody[map[string]any](t, c.do(http.MethodGet, "/account/web/me", nil, page))["id"].(string)
	return page
}

func pageLink(t *testing.T, c *stackClient, app map[string]string) string {
	t.Helper()
	rec := c.do(http.MethodPost, "/account/v1/page-link", nil, app)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	body := decodeBody[map[string]any](t, rec)
	assert.EqualValues(t, 60, body["expires_in"])
	return body["code"].(string)
}

func openPageLink(t *testing.T, c *stackClient, app map[string]string) map[string]string {
	t.Helper()
	rec := c.json(http.MethodPost, "/account/web/session/link", map[string]any{"code": pageLink(t, c, app)}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return shownPage(t, c, sessionCookie(t, rec))
}

func signInToPage(t *testing.T, c *stackClient, email, password string) map[string]string {
	t.Helper()
	rec := c.json(http.MethodPost, "/account/web/session", map[string]string{"email": email, "password": password}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return shownPage(t, c, sessionCookie(t, rec))
}

func pageSessionStatus(c *stackClient, page map[string]string) int {
	return c.do(http.MethodGet, "/account/web/session", nil, page).Code
}

func TestAccountPageOpensFromTheAppOnce(t *testing.T) {
	c := newAccountPageStack(t)
	app := c.session("lia@example.com")
	code := pageLink(t, c, app)

	rec := c.json(http.MethodPost, "/account/web/session/link", map[string]any{"code": code}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	cookie := sessionCookie(t, rec)
	assert.True(t, cookie.HttpOnly)
	assert.True(t, cookie.Secure)
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	assert.Equal(t, "/", cookie.Path)
	assert.Empty(t, cookie.Domain)
	assert.Equal(t, 3600, cookie.MaxAge)
	body := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "lia@example.com", body["email"])
	assert.Equal(t, true, body["from_app"])

	rec = c.json(http.MethodPost, "/account/web/session/link", map[string]any{"code": code}, nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "code_invalid")

	c.session("bia@example.com")
	other := signInToPage(t, c, "bia@example.com", "password123")
	code = pageLink(t, c, app)
	rec = c.json(http.MethodPost, "/account/web/session/link", map[string]any{"code": code}, other)
	require.Equal(t, http.StatusConflict, rec.Code)
	body = decodeBody[map[string]any](t, rec)
	assert.Equal(t, "other_account", body["code"])
	assert.Equal(t, "lia@example.com", body["email"])
	assert.Equal(t, http.StatusOK, pageSessionStatus(c, other))
	rec = c.json(http.MethodPost, "/account/web/session/link", map[string]any{"code": code, "replace_account": true}, other)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, other))
}

func TestAccountPageSessionStaysApartFromTheAPI(t *testing.T) {
	c := newAccountPageStack(t)
	app := c.session("lia@example.com")
	page := signInToPage(t, c, "lia@example.com", "password123")

	assert.Equal(t, http.StatusUnauthorized, c.do(http.MethodGet, "/account/v1/me/", nil, page).Code)
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, app))
	rec := c.json(http.MethodPost, "/account/web/session", map[string]string{"email": "lia@example.com", "password": "wrong password"}, nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Empty(t, rec.Result().Cookies())

	for _, header := range []map[string]string{
		{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"},
		{"Sec-Fetch-Site": "same-site", "Origin": "https://notes.example.com"},
		{"Origin": "https://evil.example"},
	} {
		header["Cookie"] = page["Cookie"]
		assert.Equal(t, http.StatusForbidden, pageSessionStatus(c, header), header)
		assert.Equal(t, http.StatusForbidden, c.do(http.MethodDelete, "/account/web/session", nil, header).Code, header)
	}
	rec = c.do(http.MethodPost, "/account/web/session", nil, map[string]string{"Content-Type": "text/plain"})
	assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
	assert.Equal(t, http.StatusOK, pageSessionStatus(c, map[string]string{
		"Cookie": page["Cookie"], "Origin": "https://sync.example.com", "Sec-Fetch-Site": "same-origin",
	}))
}

func TestAccountPageSessionsEndWithWhatOpenedThem(t *testing.T) {
	const email, password = "lia@example.com", "password123"
	newDevice := func(t *testing.T, c *stackClient) map[string]string {
		request := exchangeBody(signInCode(t, c, email, password))
		rec := c.json(http.MethodPost, "/auth/v1/token", request, nil)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		token := decodeBody[map[string]any](t, rec)["access_token"].(string)
		return map[string]string{"Authorization": "Bearer " + token, "X-Device-ID": request["device_id"]}
	}
	cases := map[string]struct {
		end             func(c *stackClient, app, other map[string]string) *httptest.ResponseRecorder
		typedSessionEnd bool
		otherAppEnds    bool
	}{
		"device signed out": {end: func(c *stackClient, app, _ map[string]string) *httptest.ResponseRecorder {
			return c.json(http.MethodPost, "/auth/v1/logout", map[string]any{}, app)
		}},
		"device removed": {end: func(c *stackClient, app, other map[string]string) *httptest.ResponseRecorder {
			return c.do(http.MethodDelete, "/devices/v1/"+app["X-Device-ID"], nil, other)
		}},
		"every device signed out": {typedSessionEnd: true, otherAppEnds: true, end: func(c *stackClient, _, other map[string]string) *httptest.ResponseRecorder {
			return c.json(http.MethodPost, "/auth/v1/logout", map[string]any{"all_devices": true}, other)
		}},
		"password changed": {typedSessionEnd: true, otherAppEnds: true, end: func(c *stackClient, app, _ map[string]string) *httptest.ResponseRecorder {
			return c.json(http.MethodPut, "/account/v1/me/password", map[string]string{
				"current_password": password, "new_password": "another password", "kdf_salt": "AAAAAAAAAAAAAAAAAAAAAA==",
			}, app)
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := newAccountPageStack(t)
			app := c.session(email)
			other := newDevice(t, c)
			fromApp, fromOther, typed := openPageLink(t, c, app), openPageLink(t, c, other), signInToPage(t, c, email, password)
			pending := pageLink(t, c, app)

			require.Less(t, tc.end(c, app, other).Code, 300)

			status := map[bool]int{true: http.StatusUnauthorized, false: http.StatusOK}
			assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, fromApp))
			assert.Equal(t, status[tc.otherAppEnds], pageSessionStatus(c, fromOther))
			assert.Equal(t, status[tc.typedSessionEnd], pageSessionStatus(c, typed))
			rec := c.json(http.MethodPost, "/account/web/session/link", map[string]any{"code": pending}, nil)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
		})
	}

	c := newAccountPageStack(t)
	c.session(email)
	page := signInToPage(t, c, email, password)
	rec := c.do(http.MethodDelete, "/account/web/session", nil, page)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Negative(t, sessionCookie(t, rec).MaxAge)
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, page))
}

func TestAccountPageChangesTheAccountOfItsSession(t *testing.T) {
	c := newAccountPageStack(t)
	app := c.session("lia@example.com")
	page := openPageLink(t, c, app)

	rec := c.do(http.MethodGet, "/account?lang=pt-BR", nil, page)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Sua conta")
	assert.NotContains(t, rec.Body.String(), "lia@example.com")
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "default-src 'none'")

	for _, route := range [][2]string{
		{http.MethodGet, "/me"}, {http.MethodPatch, "/me"}, {http.MethodPost, "/me/email"}, {http.MethodPut, "/me/avatar"},
		{http.MethodDelete, "/me/avatar"}, {http.MethodGet, "/devices"}, {http.MethodDelete, "/devices/" + app["X-Device-ID"]},
	} {
		assert.Equal(t, http.StatusUnauthorized, c.json(route[0], "/account/web"+route[1], map[string]string{}, app).Code, route)
	}

	rec = c.json(http.MethodPatch, "/account/web/me", map[string]string{"display_name": "Lia"}, page)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "Lia", decodeBody[map[string]any](t, c.do(http.MethodGet, "/account/v1/me/", nil, app))["display_name"])

	devices := decodeBody[[]map[string]any](t, c.do(http.MethodGet, "/account/web/devices", nil, page))
	require.Len(t, devices, 1)
	assert.Equal(t, true, devices[0]["is_current"])
	assert.Equal(t, http.StatusBadRequest, c.do(http.MethodDelete, "/account/web/devices/"+app["X-Device-ID"], nil, page).Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, c.do(http.MethodPut, "/account/web/me/avatar", nil, page).Code)
}

func TestPasswordGuessesInTheAccountCountAsLoginAttempts(t *testing.T) {
	c := newProtectedStack(t, map[string]string{
		"PITAYA_PROTECTION": "off", "PITAYA_PROTECTION_LOGIN_FAILURES_BEFORE_LOCKOUT": "3", "PITAYA_SERVER_PUBLIC_URL": "https://sync.example.com",
	})
	page := openPageLink(t, c, c.session("lia@example.com"))
	change := func(password string) *httptest.ResponseRecorder {
		return c.json(http.MethodPost, "/account/web/me/email", map[string]string{"password": password, "new_email": "nova@example.com"}, page)
	}
	for range 3 {
		require.Equal(t, http.StatusUnauthorized, change("wrong password").Code)
	}
	rec := change("password123")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
	assert.Equal(t, "60", rec.Header().Get("Retry-After"))
	rec = c.json(http.MethodPost, "/account/web/session", map[string]string{"email": "lia@example.com", "password": "password123"}, nil)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestAccountPageRefusesToChangeAnotherAccount(t *testing.T) {
	c := newAccountPageStack(t)
	lia := openPageLink(t, c, c.session("lia@example.com"))
	bia := openPageLink(t, c, c.session("bia@example.com"))
	stale := map[string]string{"Cookie": bia["Cookie"], "X-Account-ID": lia["X-Account-ID"]}

	for _, page := range []map[string]string{stale, {"Cookie": bia["Cookie"]}} {
		rec := c.json(http.MethodPatch, "/account/web/me", map[string]string{"display_name": "Lia"}, page)
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		body := decodeBody[map[string]any](t, rec)
		assert.Equal(t, "other_account", body["code"])
		assert.Equal(t, "bia@example.com", body["email"])
	}
	assert.Equal(t, http.StatusConflict, c.do(http.MethodGet, "/account/web/me/keys", nil, stale).Code)
}

func TestAccountPageChangesThePasswordAndTheRecoveryKey(t *testing.T) {
	c := newAccountPageStack(t)
	opener := c.session("lia@example.com")
	page := openPageLink(t, c, opener)
	otherPage := openPageLink(t, c, opener)
	filled := func(fill byte, size int) string {
		return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, size))
	}

	recovery := func(password string, fill byte) *httptest.ResponseRecorder {
		return c.json(http.MethodPut, "/account/web/me/recovery", map[string]string{"current_password": password, "recovery_wrapped_private_key": filled(fill, 60)}, page)
	}
	wrapped := func(headers map[string]string) *httptest.ResponseRecorder {
		return c.do(http.MethodGet, "/account/v1/me/recovery", nil, headers)
	}
	assert.Equal(t, http.StatusConflict, recovery("password123", 7).Code)
	assert.Equal(t, http.StatusNotFound, wrapped(opener).Code)
	rec := c.json(http.MethodPut, "/account/v1/me/keys", map[string]string{
		"current_password": "password123", "password": "password123",
		"kdf_salt": filled(1, 16), "public_key": filled(2, 32), "encrypted_private_key": filled(3, 60),
	}, opener)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusUnauthorized, recovery("", 7).Code)
	assert.Equal(t, http.StatusUnauthorized, recovery("wrong password", 7).Code)
	rec = recovery("password123", 7)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, true, decodeBody[map[string]any](t, rec)["has_recovery"])
	rec = wrapped(opener)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, map[string]any{"public_key": filled(2, 32), "recovery_wrapped_private_key": filled(7, 60)}, decodeBody[map[string]any](t, rec))
	assert.Equal(t, http.StatusUnauthorized, wrapped(page).Code)

	rec = c.json(http.MethodPut, "/account/web/me/password", map[string]string{
		"current_password": "password123", "new_password": "password456",
		"kdf_salt": filled(9, 16), "encrypted_private_key": filled(8, 60),
	}, page)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusOK, pageSessionStatus(c, page))
	assert.Equal(t, http.StatusUnauthorized, pageSessionStatus(c, otherPage))
	assert.Equal(t, http.StatusOK, c.do(http.MethodGet, "/account/v1/me/", nil, opener).Code)
	assert.Equal(t, http.StatusUnauthorized, recovery("password123", 6).Code)
	assert.Equal(t, http.StatusOK, recovery("password456", 6).Code)
}

func TestResetLinkWorksOnAServerWithoutEmail(t *testing.T) {
	c := newAccountPageStack(t)

	page := c.do(http.MethodGet, "/account/v1/password/reset?token=secret-token", nil, nil)
	require.Equal(t, http.StatusOK, page.Code)
	assert.NotContains(t, page.Body.String(), "secret-token")
	assert.Contains(t, page.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")

	unknown := map[string]string{"token": "unknown", "password": "a new long password"}
	for _, path := range []string{"/account/v1/password/reset/prepare", "/account/v1/password/reset"} {
		rec := c.json(http.MethodPost, path, unknown, nil)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
		assert.NotContains(t, rec.Body.String(), "feature_disabled", path)
	}
	assert.Contains(t, c.json(http.MethodPost, "/account/v1/password/forgot", map[string]string{"email": "a@example.com"}, nil).Body.String(), "feature_disabled")
}

func TestAccountPageFollowsRegistration(t *testing.T) {
	c := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_AUTH_REGISTRATION_MODE": "first-user"})
	page := c.do(http.MethodGet, "/account", nil, nil).Body.String()
	assert.Contains(t, page, " data-first-account>")
	assert.Contains(t, page, `data-form="register"`)

	c.session("first@example.com")
	page = c.do(http.MethodGet, "/account?lang=pt-BR", nil, nil).Body.String()
	assert.NotContains(t, page, "data-first-account")
	assert.NotContains(t, page, `data-form="register"`)
	assert.NotContains(t, page, `data-show="register"`)
	assert.Contains(t, page, "Este servidor não aceita cadastros")
}
