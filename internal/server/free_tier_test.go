package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func subscriptionEnv(extra map[string]string) map[string]string {
	env := map[string]string{
		"PITAYA_SUBSCRIPTION_ENABLED":               "true",
		"PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY":     "sk_test_free",
		"PITAYA_SUBSCRIPTION_STRIPE_PRICE_ID":       "price_free",
		"PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET": "whsec_free",
		"PITAYA_PROTECTION":                         "off",
	}
	for key, value := range extra {
		env[key] = value
	}
	return env
}

func uploadBytes(t *testing.T, stack *stackClient, headers map[string]string, vaultID, path string, data []byte) *http.Response {
	t.Helper()
	sum := sha256.Sum256(data)
	reqHeaders := map[string]string{}
	for key, value := range headers {
		reqHeaders[key] = value
	}
	reqHeaders["Content-Type"] = "application/octet-stream"
	reqHeaders["X-File-Path"] = path
	reqHeaders["X-Local-Hash"] = "sha256:" + hex.EncodeToString(sum[:8])
	reqHeaders["X-Content-Type"] = "text/markdown"
	reqHeaders["Content-Length"] = strconv.Itoa(len(data))
	rec := stack.do(http.MethodPost, "/sync/v1/vaults/"+vaultID+"/files", bytes.NewReader(data), reqHeaders)
	return rec.Result()
}

func TestFreePlanCanSyncAndReportsUsage(t *testing.T) {
	stack := newProtectedStack(t, subscriptionEnv(nil))
	headers := stack.session("free-sync@example.com")
	vaultID := stack.vault(headers)

	rec := stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files/list", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = stack.do(http.MethodGet, "/subscription/v1/usage", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var usage map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usage))
	assert.Equal(t, "free", usage["plan"])
	assert.Equal(t, float64(100<<20), usage["storage_limit_bytes"])
	assert.Equal(t, float64(3), usage["vaults_limit"])
	assert.Equal(t, float64(5), usage["devices_limit"])
	assert.Equal(t, float64(1), usage["vaults_owned"])

	rec = stack.do(http.MethodGet, "/subscription/v1/status", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var status map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &status))
	assert.Equal(t, "free", status["plan"])
	assert.Equal(t, false, status["entitled"])

	rec = stack.do(http.MethodGet, "/account/v1/overview", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var overview map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &overview))
	usageBlock, ok := overview["usage"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "free", usageBlock["plan"])
}

func TestFreePlanRejectsUploadOverStorageQuota(t *testing.T) {
	stack := newProtectedStack(t, subscriptionEnv(map[string]string{
		"PITAYA_SUBSCRIPTION_FREE_STORAGE": "16",
	}))
	headers := stack.session("free-quota@example.com")
	vaultID := stack.vault(headers)

	resp := uploadBytes(t, stack, headers, vaultID, "big.md", []byte("0123456789abcdef!"))
	assert.Equal(t, http.StatusInsufficientStorage, resp.StatusCode)

	rec := stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files/list", nil, headers)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestDragonPlanUsesHigherStorageLimit(t *testing.T) {
	t.Setenv("PITAYA_USE_FAKE_REPOS", "true")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "protection-test-secret-with-32-characters")
	for key, value := range subscriptionEnv(map[string]string{
		"PITAYA_SUBSCRIPTION_FREE_STORAGE":   "16",
		"PITAYA_SUBSCRIPTION_DRAGON_STORAGE": "64",
	}) {
		t.Setenv(key, value)
	}
	cfg, err := config.Load()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	infra, closeInfra, err := server.NewInfra(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(closeInfra)
	stack := &stackClient{t: t, handler: server.New(ctx, cfg, infra).Handler()}

	headers, userID := stack.sessionUser("dragon@example.com")
	now := time.Now()
	require.NoError(t, infra.Repos.Subscriptions.Create(ctx, &domain.Subscription{
		ID:                 uuid.New(),
		UserID:             userID,
		ExternalCustomerID: "cust_dragon",
		Status:             domain.SubscriptionStatusActive,
		CurrentPeriodStart: now.Add(-time.Hour),
		CurrentPeriodEnd:   now.Add(time.Hour),
		CreatedAt:          now,
		UpdatedAt:          now,
	}))

	vaultID := stack.vault(headers)
	resp := uploadBytes(t, stack, headers, vaultID, "dragon.md", []byte("0123456789abcdef!"))
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	rec := stack.do(http.MethodGet, "/subscription/v1/usage", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var usage map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &usage))
	assert.Equal(t, "dragon", usage["plan"])
	assert.Equal(t, float64(64), usage["storage_limit_bytes"])
}

func TestExpiredSubscriptionFallsBackToFree(t *testing.T) {
	t.Setenv("PITAYA_USE_FAKE_REPOS", "true")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "protection-test-secret-with-32-characters")
	for key, value := range subscriptionEnv(nil) {
		t.Setenv(key, value)
	}
	cfg, err := config.Load()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	infra, closeInfra, err := server.NewInfra(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(closeInfra)
	stack := &stackClient{t: t, handler: server.New(ctx, cfg, infra).Handler()}

	headers, userID := stack.sessionUser("expired@example.com")
	now := time.Now()
	require.NoError(t, infra.Repos.Subscriptions.Create(ctx, &domain.Subscription{
		ID:                 uuid.New(),
		UserID:             userID,
		ExternalCustomerID: "cust_expired",
		Status:             domain.SubscriptionStatusActive,
		CurrentPeriodStart: now.Add(-48 * time.Hour),
		CurrentPeriodEnd:   now.Add(-24 * time.Hour),
		CreatedAt:          now,
		UpdatedAt:          now,
	}))

	vaultID := stack.vault(headers)
	rec := stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files/list", nil, headers)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = stack.do(http.MethodGet, "/subscription/v1/status", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var status map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &status))
	assert.Equal(t, "free", status["plan"])
	assert.Equal(t, false, status["entitled"])
}

func TestFreePlanCapsOwnedVaults(t *testing.T) {
	stack := newProtectedStack(t, subscriptionEnv(map[string]string{
		"PITAYA_SUBSCRIPTION_FREE_VAULTS": "1",
	}))
	headers := stack.session("free-vaults@example.com")
	stack.vault(headers)
	rec := stack.json(http.MethodPost, "/vaults/v1/", map[string]string{"name": "Second", "encryption_mode": "e2e"}, headers)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), `"code":"limit_reached"`)
}

func TestSelfHostWithoutSubscriptionHasNoPlanQuota(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("selfhost@example.com")
	vaultID := stack.vault(headers)
	resp := uploadBytes(t, stack, headers, vaultID, "notes.md", bytes.Repeat([]byte("a"), 2048))
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	rec := stack.do(http.MethodGet, "/subscription/v1/usage", nil, headers)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
