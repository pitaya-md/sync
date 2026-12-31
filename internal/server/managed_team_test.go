package server_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestManagedVaultReturnsKeyAndRejectsManualGrant(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_FEATURES": "collab,avatars,guests,public_links,agents"})
	owner := stack.session("managed-owner@example.com")
	memberHeaders, memberID := stack.sessionUser("managed-member@example.com")

	rec := stack.json(http.MethodPost, "/vaults/v1/", map[string]string{"name": "Managed", "encryption_mode": "managed"}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	assert.Equal(t, "managed", created["encryption_mode"])
	assert.Equal(t, true, created["has_key"])
	vaultID := created["id"].(string)

	rec = stack.json(http.MethodPost, "/vaults/v1/", map[string]string{"name": "No mode"}, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/keys/me", nil, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var ownerKey map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ownerKey))
	raw, err := base64.StdEncoding.DecodeString(ownerKey["encrypted_key"].(string))
	require.NoError(t, err)
	require.Len(t, raw, 32)

	rec = stack.json(http.MethodPost, "/vaults/v1/"+vaultID+"/invites/", map[string]string{"invitee_email": "managed-member@example.com", "role": "editor"}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var invite map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &invite))
	rec = stack.json(http.MethodPost, "/vaults/v1/invites/accept", map[string]string{"token": invite["invite_token"].(string)}, memberHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/keys/me", nil, memberHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var memberKey map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &memberKey))
	assert.Equal(t, ownerKey["encrypted_key"], memberKey["encrypted_key"])

	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/keys/pending", nil, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	rec = stack.json(http.MethodPut, "/vaults/v1/"+vaultID+"/keys/"+memberID.String(), map[string]string{"encrypted_key": base64.StdEncoding.EncodeToString([]byte("sealed"))}, owner)
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/encryption", nil, owner)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestTeamMembershipDoesNotOpenVaultUntilAssigned(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_FEATURES": "collab,avatars,guests,public_links,agents"})
	owner := stack.session("team-owner@example.com")
	memberHeaders, memberID := stack.sessionUser("team-member@example.com")

	rec := stack.json(http.MethodPost, "/teams/v1/", map[string]string{"name": "Studio"}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var team map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &team))
	teamID := team["id"].(string)

	rec = stack.json(http.MethodPost, "/teams/v1/"+teamID+"/invites/", map[string]string{"invitee_email": "team-member@example.com", "role": "member"}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var invite map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &invite))
	rec = stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]string{"token": invite["invite_token"].(string)}, memberHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = stack.json(http.MethodPost, "/vaults/v1/", map[string]any{"name": "Team vault", "encryption_mode": "managed", "team_id": teamID}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var vault map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &vault))
	vaultID := vault["id"].(string)
	assert.Equal(t, teamID, vault["team_id"])

	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/", nil, memberHeaders)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	rec = stack.json(http.MethodPost, "/teams/v1/"+teamID+"/vaults/"+vaultID+"/members", map[string]string{"user_id": memberID.String(), "role": "editor"}, owner)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/", nil, memberHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/keys/me", nil, memberHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = stack.do(http.MethodDelete, "/teams/v1/"+teamID+"/members/"+memberID.String(), nil, memberHeaders)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/", nil, memberHeaders)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func createManagedAgent(t *testing.T, stack *stackClient, headers map[string]string, vaultID string, auth []byte) string {
	t.Helper()
	id := uuid.NewString()
	sum := sha256.Sum256(auth)
	body := map[string]any{
		"id": id, "name": "Managed agent", "folders": []string{"Aulas/"}, "memory_folder": "Memory/",
		"auth_hash":  base64.StdEncoding.EncodeToString(sum[:]),
		"public_key": base64.StdEncoding.EncodeToString(random32(t)),
	}
	rec := stack.json(http.MethodPost, "/vaults/v1/"+vaultID+"/agents/", body, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return id
}

func TestManagedAgentExchangeReturnsVaultKey(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_FEATURES": "agents"})
	headers := stack.session("managed-agent@example.com")
	rec := stack.json(http.MethodPost, "/vaults/v1/", map[string]string{"name": "Agent managed", "encryption_mode": "managed"}, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var vault map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &vault))
	vaultID := vault["id"].(string)

	auth := random32(t)
	id := createManagedAgent(t, stack, headers, vaultID, auth)
	token := exchangeAgent(t, stack, id, auth)
	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/keys/me", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var key map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &key))

	rec = stack.json(http.MethodPost, "/auth/v1/agent-token", map[string]string{
		"id": id, "auth": base64.RawURLEncoding.EncodeToString(auth),
	}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var exchanged map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &exchanged))
	assert.Equal(t, key["encrypted_key"], exchanged["encrypted_vault_key"])
	assert.NotEmpty(t, token["Authorization"])
}
