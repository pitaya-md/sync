package feature

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCapabilitiesIncludesProtocolRange(t *testing.T) {
	handler := CapabilitiesHandler(Set{TenancyMode: "single", RegistrationMode: "open"}, Limits{Protection: "standard"}, "test", func(context.Context) (bool, error) {
		return true, nil
	})
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/meta/v1/capabilities", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var body map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	assert.Equal(t, "pitaya-sync", body["product"])
	assert.Equal(t, "test", body["version"])
	protocol, ok := body["protocol"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(1), protocol["min"])
	assert.Equal(t, float64(1), protocol["max"])
}

func TestCapabilitiesEmptyServer(t *testing.T) {
	handler := CapabilitiesHandler(Set{TenancyMode: "single", RegistrationMode: "first-user"}, Limits{Protection: "standard"}, "test", func(context.Context) (bool, error) {
		return false, nil
	})
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/meta/v1/capabilities", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var body map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	features := body["features"].(map[string]any)
	assert.Equal(t, true, features["first_account"])
	assert.Equal(t, true, features["registration_available"])
	assert.Equal(t, true, features["browser_sign_in"])
}

func TestCapabilitiesWithAccount(t *testing.T) {
	var lookups atomic.Int32
	handler := CapabilitiesHandler(Set{TenancyMode: "single", RegistrationMode: "first-user"}, Limits{Protection: "standard"}, "test", func(context.Context) (bool, error) {
		lookups.Add(1)
		return true, nil
	})

	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/meta/v1/capabilities", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "public, max-age=60", rec.Header().Get("Cache-Control"))

	var body map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	features := body["features"].(map[string]any)
	assert.Equal(t, false, features["first_account"])
	assert.Equal(t, false, features["registration_available"])

	rec = httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/meta/v1/capabilities", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int32(1), lookups.Load())
}

func TestCapabilitiesClosedRegistration(t *testing.T) {
	handler := CapabilitiesHandler(Set{TenancyMode: "single", RegistrationMode: "closed"}, Limits{Protection: "standard"}, "test", func(context.Context) (bool, error) {
		return false, nil
	})
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/meta/v1/capabilities", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var body map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	features := body["features"].(map[string]any)
	assert.Equal(t, true, features["first_account"])
	assert.Equal(t, false, features["registration_available"])
	assert.Equal(t, "closed", features["registration_mode"])
}

func TestCapabilitiesDatabaseUnavailable(t *testing.T) {
	handler := CapabilitiesHandler(Set{TenancyMode: "single", RegistrationMode: "open"}, Limits{Protection: "standard"}, "test", func(context.Context) (bool, error) {
		return false, errors.New("db down")
	})
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/meta/v1/capabilities", nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)

	var body map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	assert.Equal(t, "database_unavailable", body["code"])
}

func TestCapabilitiesOpenRegistrationWithAccount(t *testing.T) {
	handler := CapabilitiesHandler(Set{TenancyMode: "single", RegistrationMode: "open"}, Limits{Protection: "standard"}, "test", func(context.Context) (bool, error) {
		return true, nil
	})
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/meta/v1/capabilities", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var body map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	features := body["features"].(map[string]any)
	assert.Equal(t, false, features["first_account"])
	assert.Equal(t, true, features["registration_available"])
}
