package server_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCapabilitiesRegistrationState(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{
		"PITAYA_AUTH_REGISTRATION_MODE": "first-user",
	})

	rec := stack.do(http.MethodGet, "/meta/v1/capabilities", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var empty map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&empty))
	assert.Equal(t, "pitaya-sync", empty["product"])
	features := empty["features"].(map[string]any)
	assert.Equal(t, true, features["first_account"])
	assert.Equal(t, true, features["registration_available"])
	assert.Equal(t, true, features["browser_sign_in"])
	assert.Equal(t, true, features["account_page"])

	stack.session("owner@example.com")

	rec = stack.do(http.MethodGet, "/meta/v1/capabilities", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "public, max-age=60", rec.Header().Get("Cache-Control"))

	var filled map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&filled))
	features = filled["features"].(map[string]any)
	assert.Equal(t, false, features["first_account"])
	assert.Equal(t, false, features["registration_available"])
}

func TestCapabilitiesClosedRegistration(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{
		"PITAYA_AUTH_REGISTRATION_MODE": "closed",
	})

	rec := stack.do(http.MethodGet, "/meta/v1/capabilities", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var body map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	features := body["features"].(map[string]any)
	assert.Equal(t, true, features["first_account"])
	assert.Equal(t, false, features["registration_available"])
	assert.Equal(t, "closed", features["registration_mode"])
}

func TestAnUnknownRouteHasItsOwnCode(t *testing.T) {
	rec := newProtectedStack(t, nil).do(http.MethodGet, "/sync/v9/files", nil, nil)
	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), `"code":"route_not_found"`)
}
