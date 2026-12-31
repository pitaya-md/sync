package server_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHistoryCleanupKeepsWhatIsStillNeeded(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner := stack.session("owner@example.com")
	vaultID := stack.vault(owner)
	base := "/sync/v1/vaults/" + vaultID
	status := func(method, path string) int {
		return stack.do(method, base+path, nil, owner).Code
	}

	uploadText(t, stack, owner, vaultID, "live.md", "one")
	uploadText(t, stack, owner, vaultID, "live.md", "three")
	delta := map[string]any{"file_path": "live.md", "base_version": 2, "checksum": "c3", "size_bytes": 6, "encrypted_data": "YWJjZA=="}
	rec := stack.json(http.MethodPost, base+"/files/deltas", delta, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	uploadText(t, stack, owner, vaultID, "gone.md", "12345678")
	require.Less(t, status(http.MethodDelete, "/files?path=gone.md"), 300)

	usage := decodeBody[map[string]any](t, stack.do(http.MethodGet, base+"/history/usage", nil, owner))
	assert.Equal(t, map[string]any{"count": 1.0, "bytes": 3.0}, usage["old_versions"])
	assert.Equal(t, map[string]any{"count": 1.0, "bytes": 8.0}, usage["deleted_files"])
	assert.Equal(t, 11.0, usage["reclaimable_bytes"])

	uploadText(t, stack, owner, vaultID, "live.md", "newer")
	uploadText(t, stack, owner, vaultID, "late.md", "late")
	require.Less(t, status(http.MethodDelete, "/files?path=late.md"), 300)

	require.Equal(t, http.StatusBadRequest, stack.json(http.MethodPost, base+"/history/purge", map[string]any{}, owner).Code)
	rec = stack.json(http.MethodPost, base+"/history/purge", map[string]any{"before": usage["as_of"]}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, map[string]any{"freed_bytes": 11.0, "has_more": false}, decodeBody[map[string]any](t, rec))

	assert.Equal(t, http.StatusNotFound, status(http.MethodGet, "/files?path=live.md&version=1"))
	kept := stack.do(http.MethodGet, base+"/files?path=live.md&version=2", nil, owner)
	assert.Equal(t, "three", kept.Body.String())
	assert.Equal(t, "newer", stack.do(http.MethodGet, base+"/files?path=live.md", nil, owner).Body.String())
	history := decodeBody[[]map[string]any](t, stack.do(http.MethodGet, base+"/files/history?path=live.md", nil, owner))
	require.Len(t, history, 3)
	assert.Equal(t, true, history[0]["purged"])
	assert.Nil(t, history[1]["purged"])

	assert.Equal(t, http.StatusNotFound, status(http.MethodPost, "/files/restore?path=gone.md"))
	stale := map[string]any{"file_path": "gone.md", "base_version": 2, "checksum": "c", "size_bytes": 3, "encrypted_data": "YWJj"}
	assert.Equal(t, http.StatusConflict, stack.json(http.MethodPost, base+"/files/deltas", stale, owner).Code)
	assert.Equal(t, http.StatusOK, status(http.MethodPost, "/files/restore?path=late.md"))
	listed := decodeBody[[]map[string]any](t, stack.do(http.MethodGet, base+"/files/list?include_deleted=true", nil, owner))
	require.Len(t, listed, 3)
	assert.Equal(t, []any{"gone.md", true, true}, []any{listed[0]["file_path"], listed[0]["deleted"], listed[0]["purged"]})

	uploadText(t, stack, owner, vaultID, "gone.md", "back again")
	info := decodeBody[map[string]any](t, stack.do(http.MethodGet, base+"/files/info?path=gone.md", nil, owner))
	assert.Equal(t, 3.0, info["version"])
	assert.Nil(t, info["purged"])
}

func TestHistoryCleanupIsForTheOwner(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner, admin := stack.session("owner@example.com"), stack.session("admin@example.com")
	vaultID := stack.vault(owner)
	rec := stack.json(http.MethodPost, "/vaults/v1/"+vaultID+"/invites/", map[string]any{"invitee_email": "admin@example.com", "role": "admin"}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	rec = stack.json(http.MethodPost, "/vaults/v1/invites/accept", map[string]any{"token": decodeBody[map[string]any](t, rec)["invite_token"]}, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	base := "/sync/v1/vaults/" + vaultID + "/history"
	assert.Equal(t, http.StatusForbidden, stack.do(http.MethodGet, base+"/usage", nil, admin).Code)
	assert.Equal(t, http.StatusForbidden, stack.json(http.MethodPost, base+"/purge", map[string]any{"before": "2030-01-01T00:00:00Z"}, admin).Code)
}
