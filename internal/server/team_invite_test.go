package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	return out
}

func createTeam(t *testing.T, stack *stackClient, headers map[string]string, name string) string {
	t.Helper()
	rec := stack.json(http.MethodPost, "/teams/v1/", map[string]string{"name": name}, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return decodeBody[map[string]any](t, rec)["id"].(string)
}

func inviteToTeam(t *testing.T, stack *stackClient, headers map[string]string, teamID string, payload map[string]any) map[string]any {
	t.Helper()
	rec := stack.json(http.MethodPost, "/teams/v1/"+teamID+"/invites/", payload, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return decodeBody[map[string]any](t, rec)
}

func TestTeamInviteLinkPreviewsAndDeclines(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_SERVER_PUBLIC_URL": "https://sync.example.com"})
	owner := stack.session("owner@example.com")
	teamID := createTeam(t, stack, owner, "Studio <b>")
	invite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "guest@example.com"})
	token := invite["invite_token"].(string)
	assert.Equal(t, "https://sync.example.com/team-invite/"+token, invite["invite_url"])

	rec := stack.do(http.MethodGet, "/team-invites/v1/"+token, nil, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	preview := decodeBody[map[string]any](t, rec)
	assert.Equal(t, "Studio <b>", preview["team_name"])
	assert.Equal(t, "member", preview["role"])
	assert.Equal(t, float64(1), preview["member_count"])

	page := stack.do(http.MethodGet, "/team-invite/"+token, nil, map[string]string{"Accept-Language": "pt-BR"})
	require.Equal(t, http.StatusOK, page.Code)
	assert.Contains(t, page.Body.String(), "pitaya://team-invite/"+token+"?server="+url.QueryEscape("https://sync.example.com"))
	assert.Contains(t, page.Body.String(), "convidou você para um time")
	assert.NotContains(t, page.Body.String(), "Studio <b>")

	declined := stack.do(http.MethodPost, "/team-invite/"+token+"/decline", nil, nil)
	require.Equal(t, http.StatusOK, declined.Code)
	assert.Equal(t, http.StatusNotFound, stack.do(http.MethodGet, "/team-invites/v1/"+token, nil, nil).Code)
	assert.Equal(t, http.StatusNotFound, stack.do(http.MethodGet, "/team-invite/"+token, nil, nil).Code)
}

func TestTeamInviteDeclineByToken(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner := stack.session("owner@example.com")
	guest := stack.session("guest@example.com")
	teamID := createTeam(t, stack, owner, "Studio")
	invite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "guest@example.com"})

	rec := stack.json(http.MethodPost, "/teams/v1/invites/decline", map[string]any{"token": invite["invite_token"]}, guest)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	rec = stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": invite["invite_token"]}, guest)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, http.StatusBadRequest, stack.json(http.MethodPost, "/teams/v1/invites/decline", map[string]any{}, guest).Code)
	inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "guest@example.com"})
}

func TestTeamInviteByIDNeedsTrustedEmail(t *testing.T) {
	cases := []struct {
		driver string
		status int
		code   string
	}{
		{driver: "log", status: http.StatusForbidden, code: "email_not_verified"},
		{driver: "none", status: http.StatusNotFound, code: "feature_disabled"},
	}
	for _, tc := range cases {
		t.Run(tc.driver, func(t *testing.T) {
			stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_MAIL_DRIVER": tc.driver})
			owner := stack.session("owner@example.com")
			guest := stack.session("guest@example.com")
			stack.unverify("guest@example.com")
			teamID := createTeam(t, stack, owner, "Studio")
			invite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "guest@example.com"})

			rec := stack.do(http.MethodGet, "/teams/v1/invites", nil, guest)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.JSONEq(t, "[]", rec.Body.String())
			for _, action := range []string{"accept", "decline"} {
				rec = stack.json(http.MethodPost, "/teams/v1/invites/"+action, map[string]any{"invite_id": invite["id"]}, guest)
				assert.Equal(t, tc.status, rec.Code, action)
				assert.Equal(t, tc.code, decodeBody[map[string]any](t, rec)["code"], action)
			}
			rec = stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": invite["invite_token"]}, guest)
			assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		})
	}
}

func TestTeamOwnerKeepsRoleAfterOpeningOwnInvite(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner := stack.session("owner@example.com")
	teamID := createTeam(t, stack, owner, "Studio")
	invite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "guest@example.com", "role": "admin"})

	rec := stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": invite["invite_token"]}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "owner", decodeBody[map[string]any](t, rec)["role"])
}

func createTeamVault(t *testing.T, stack *stackClient, headers map[string]string, teamID, name string) string {
	t.Helper()
	rec := stack.json(http.MethodPost, "/vaults/v1/", map[string]any{"name": name, "encryption_mode": "managed", "team_id": teamID}, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return decodeBody[map[string]any](t, rec)["id"].(string)
}

func TestTeamInviteOpensChosenVaults(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner := stack.session("owner@example.com")
	guest := stack.session("guest@example.com")
	teamID := createTeam(t, stack, owner, "Studio")
	open := createTeamVault(t, stack, owner, teamID, "Open")
	narrowed := createTeamVault(t, stack, owner, teamID, "Narrowed")
	closed := createTeamVault(t, stack, owner, teamID, "Closed")
	payload := map[string]any{"id": uuid.NewString(), "invitee_email": "guest@example.com", "vaults": []map[string]string{
		{"vault_id": open, "role": "viewer"}, {"vault_id": narrowed, "role": "editor"},
	}}
	invite := inviteToTeam(t, stack, owner, teamID, payload)
	require.Len(t, invite["vaults"], 2)

	replay := inviteToTeam(t, stack, owner, teamID, payload)
	page := stack.do(http.MethodGet, "/team-invite/"+replay["invite_token"].(string), nil, nil)
	assert.Contains(t, page.Body.String(), "Narrowed, Open")
	changed := map[string]any{"id": payload["id"], "invitee_email": "guest@example.com", "vaults": []map[string]string{{"vault_id": open, "role": "admin"}}}
	rec := stack.json(http.MethodPost, "/teams/v1/"+teamID+"/invites/", changed, owner)
	assert.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())

	rec = stack.json(http.MethodPatch, "/vaults/v1/"+narrowed+"/", map[string]any{"allowed_email_domains": []string{"studio.com"}}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": replay["invite_token"]}, guest)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = stack.do(http.MethodGet, "/vaults/v1/"+open+"/", nil, guest)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "viewer", decodeBody[map[string]any](t, rec)["role"])
	for _, vaultID := range []string{narrowed, closed} {
		assert.Equal(t, http.StatusForbidden, stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/", nil, guest).Code)
	}
}

func TestTeamInviteVaultsAreChecked(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner := stack.session("owner@example.com")
	admin, adminID := stack.sessionUser("admin@example.com")
	guest := stack.session("guest@example.com")
	teamID := createTeam(t, stack, owner, "Studio")
	vaultID := createTeamVault(t, stack, owner, teamID, "Notes")
	otherTeam := createTeam(t, stack, owner, "Other")
	foreign := createTeamVault(t, stack, owner, otherTeam, "Foreign")

	for name, tc := range map[string]struct {
		vaults []map[string]string
		status int
	}{
		"vault of another team": {[]map[string]string{{"vault_id": foreign, "role": "viewer"}}, http.StatusNotFound},
		"owner role":            {[]map[string]string{{"vault_id": vaultID, "role": "owner"}}, http.StatusBadRequest},
		"repeated vault":        {[]map[string]string{{"vault_id": vaultID, "role": "viewer"}, {"vault_id": vaultID, "role": "admin"}}, http.StatusBadRequest},
	} {
		rec := stack.json(http.MethodPost, "/teams/v1/"+teamID+"/invites/", map[string]any{"invitee_email": "guest@example.com", "vaults": tc.vaults}, owner)
		assert.Equal(t, tc.status, rec.Code, name)
	}

	adminInvite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "admin@example.com", "role": "admin"})
	require.Equal(t, http.StatusOK, stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": adminInvite["invite_token"]}, admin).Code)
	invite := inviteToTeam(t, stack, admin, teamID, map[string]any{"invitee_email": "guest@example.com", "vaults": []map[string]string{{"vault_id": vaultID, "role": "editor"}}})
	require.Equal(t, http.StatusNoContent, stack.do(http.MethodDelete, "/teams/v1/"+teamID+"/members/"+adminID.String(), nil, owner).Code)

	rec := stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": invite["invite_token"]}, guest)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, http.StatusForbidden, stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/", nil, guest).Code)
}

func TestTeamInviteToVaultWithDomainsNeedsVerifiedEmail(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_MAIL_DRIVER": "log"})
	owner := stack.session("owner@example.com")
	guest := stack.session("guest@example.com")
	stack.unverify("guest@example.com")
	teamID := createTeam(t, stack, owner, "Studio")
	vaultID := createTeamVault(t, stack, owner, teamID, "Notes")
	rec := stack.json(http.MethodPatch, "/vaults/v1/"+vaultID+"/", map[string]any{"allowed_email_domains": []string{"example.com"}}, owner)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	refused := map[string]any{"invitee_email": "guest@other.com", "vaults": []map[string]string{{"vault_id": vaultID, "role": "editor"}}}
	rec = stack.json(http.MethodPost, "/teams/v1/"+teamID+"/invites/", refused, owner)
	assert.Equal(t, "domain_not_allowed", decodeBody[map[string]any](t, rec)["code"])

	invite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "guest@example.com", "vaults": []map[string]string{{"vault_id": vaultID, "role": "editor"}}})
	rec = stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": invite["invite_token"]}, guest)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Equal(t, "email_not_verified", decodeBody[map[string]any](t, rec)["code"])
}

func TestTeamManagersControlVaultMembers(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner, ownerID := stack.sessionUser("owner@example.com")
	admin, adminID := stack.sessionUser("admin@example.com")
	otherAdmin, otherAdminID := stack.sessionUser("other@example.com")
	member, memberID := stack.sessionUser("member@example.com")
	teamID := createTeam(t, stack, owner, "Studio")
	vaultID := createTeamVault(t, stack, owner, teamID, "Notes")
	vaults := "/teams/v1/" + teamID + "/vaults/"
	for _, person := range []struct {
		email, role string
		headers     map[string]string
	}{{"admin@example.com", "admin", admin}, {"other@example.com", "admin", otherAdmin}, {"member@example.com", "member", member}} {
		invite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": person.email, "role": person.role})
		require.Equal(t, http.StatusOK, stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": invite["invite_token"]}, person.headers).Code)
	}
	for _, id := range []uuid.UUID{memberID, otherAdminID} {
		rec := stack.json(http.MethodPost, vaults+vaultID+"/members", map[string]string{"user_id": id.String(), "role": "viewer"}, admin)
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	}

	rec := stack.do(http.MethodGet, vaults+"?include=members", nil, admin)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	listed := decodeBody[[]map[string]any](t, rec)
	require.Len(t, listed, 1)
	assert.Equal(t, float64(3), listed[0]["member_count"])
	assert.Equal(t, false, listed[0]["has_key"])
	require.Len(t, listed[0]["members"], 3)
	assert.Equal(t, http.StatusForbidden, stack.do(http.MethodGet, vaults+"?include=members", nil, member).Code)

	change := func(headers map[string]string, target uuid.UUID, role string) int {
		return stack.json(http.MethodPatch, vaults+vaultID+"/members/"+target.String(), map[string]string{"role": role}, headers).Code
	}
	remove := func(headers map[string]string, target uuid.UUID) int {
		return stack.do(http.MethodDelete, vaults+vaultID+"/members/"+target.String(), nil, headers).Code
	}
	assert.Equal(t, http.StatusForbidden, change(admin, ownerID, "viewer"), "vault owner")
	assert.Equal(t, http.StatusForbidden, remove(admin, ownerID), "vault owner")
	assert.Equal(t, http.StatusForbidden, change(admin, otherAdminID, "editor"), "another admin")
	assert.Equal(t, http.StatusForbidden, remove(admin, otherAdminID), "another admin")
	assert.Equal(t, http.StatusForbidden, change(member, memberID, "admin"), "own role as a member")
	assert.Equal(t, http.StatusNotFound, change(owner, adminID, "editor"), "not in the vault")
	assert.Equal(t, http.StatusBadRequest, change(owner, memberID, "owner"), "owner role")

	require.Equal(t, http.StatusOK, change(admin, memberID, "editor"))
	rec = stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/", nil, member)
	assert.Equal(t, "editor", decodeBody[map[string]any](t, rec)["role"])
	require.Equal(t, http.StatusNoContent, remove(admin, memberID))
	assert.Equal(t, http.StatusForbidden, stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/", nil, member).Code)
	assert.Equal(t, http.StatusOK, stack.do(http.MethodGet, "/teams/v1/"+teamID+"/", nil, member).Code)
	assert.Equal(t, http.StatusNoContent, remove(owner, otherAdminID))

	personal := stack.json(http.MethodPost, "/vaults/v1/", map[string]string{"name": "Mine", "encryption_mode": "managed"}, member)
	personalID := decodeBody[map[string]any](t, personal)["id"].(string)
	rec = stack.do(http.MethodDelete, vaults+personalID+"/members/"+memberID.String(), nil, owner)
	assert.Equal(t, http.StatusNotFound, rec.Code, "vault outside the team")
}
