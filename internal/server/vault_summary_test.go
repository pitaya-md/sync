package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func uploadText(t *testing.T, stack *stackClient, headers map[string]string, vaultID, path, content string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/sync/v1/vaults/"+vaultID+"/files", strings.NewReader(content))
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-File-Path", path)
	req.Header.Set("X-Local-Hash", path+content)
	rec := httptest.NewRecorder()
	stack.handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
}

func vaultSummary(t *testing.T, stack *stackClient, headers map[string]string) map[string]any {
	t.Helper()
	rec := stack.do(http.MethodGet, "/vaults/v1/?include=summary", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	vaults := decodeBody[[]map[string]any](t, rec)
	require.Len(t, vaults, 1)
	return vaults[0]["summary"].(map[string]any)
}

func TestVaultSummaryCountsOnlyReadableFiles(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner := stack.session("owner@example.com")
	vaultID := stack.vault(owner)
	empty := vaultSummary(t, stack, owner)
	assert.Equal(t, float64(0), empty["file_count"])
	assert.Nil(t, empty["last_change_at"])
	assert.Equal(t, false, empty["has_member_keys"])

	members := map[string]map[string]string{}
	for role, grants := range map[string][]map[string]any{"viewer": nil, "guest": {{"path": "open/", "can_write": false}}} {
		members[role] = stack.session(role + "@example.com")
		payload := map[string]any{"invitee_email": role + "@example.com", "role": role}
		if grants != nil {
			payload["grants"] = grants
		}
		rec := stack.json(http.MethodPost, "/vaults/v1/"+vaultID+"/invites/", payload, owner)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		token := decodeBody[map[string]any](t, rec)["invite_token"]
		rec = stack.json(http.MethodPost, "/vaults/v1/invites/accept", map[string]any{"token": token}, members[role])
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	}
	assert.Nil(t, vaultSummary(t, stack, members["guest"])["last_change_at"])

	uploadText(t, stack, owner, vaultID, "open/a.md", "1234")
	uploadText(t, stack, owner, vaultID, "open/b.PNG", "123")
	uploadText(t, stack, owner, vaultID, "open/gone.md", "12")
	uploadText(t, stack, owner, vaultID, ".pitaya/inbox.md", "1")
	rec := stack.do(http.MethodDelete, "/sync/v1/vaults/"+vaultID+"/files?path=open/gone.md", nil, owner)
	require.Less(t, rec.Code, 300, rec.Body.String())
	rec = stack.json(http.MethodPut, "/vaults/v1/"+vaultID+"/access", map[string]any{"path": "secret/", "restricted": true, "entries": []any{}}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	before := vaultSummary(t, stack, members["viewer"])
	uploadText(t, stack, owner, vaultID, "secret/plan.md", "12345678")

	full := vaultSummary(t, stack, owner)
	assert.Equal(t, []any{float64(2), float64(4), float64(16)}, []any{full["note_count"], full["file_count"], full["content_bytes"]})
	restricted := vaultSummary(t, stack, members["viewer"])
	assert.Equal(t, before, restricted)
	assert.Equal(t, []any{float64(1), float64(3), float64(8)}, []any{restricted["note_count"], restricted["file_count"], restricted["content_bytes"]})
	guest := vaultSummary(t, stack, members["guest"])
	assert.Equal(t, []any{float64(1), float64(2), float64(7)}, []any{guest["note_count"], guest["file_count"], guest["content_bytes"]})

	rec = stack.do(http.MethodGet, "/vaults/v1/", nil, owner)
	assert.NotContains(t, rec.Body.String(), "summary")
	rec = stack.do(http.MethodGet, "/vaults/v1/?include=files", nil, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
