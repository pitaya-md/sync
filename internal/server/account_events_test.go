package server_test

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func openStream(t *testing.T, server *httptest.Server, path string, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+path, nil)
	require.NoError(t, err)
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func openAccountEvents(t *testing.T, server *httptest.Server, headers map[string]string) *sseReader {
	t.Helper()
	resp := openStream(t, server, "/account/v1/events", headers)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return newSSEReader(bufio.NewScanner(resp.Body))
}

func TestAccountStreamDoesNotPushOutVaultStreams(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_PROTECTION_MAX_SSE_PER_USER": "1", "PITAYA_PROTECTION_MAX_SSE_TOTAL": "3"})
	owner, second, third := stack.session("owner@example.com"), stack.session("second@example.com"), stack.session("third@example.com")
	vaultEvents := "/sync/v1/vaults/" + stack.vault(owner) + "/events"
	server := httptest.NewServer(stack.handler)
	t.Cleanup(server.Close)

	assert.Equal(t, http.StatusOK, openStream(t, server, "/account/v1/events", owner).StatusCode)
	assert.Equal(t, http.StatusOK, openStream(t, server, vaultEvents, owner).StatusCode)
	assert.Equal(t, http.StatusServiceUnavailable, openStream(t, server, "/account/v1/events", owner).StatusCode)
	assert.Equal(t, http.StatusServiceUnavailable, openStream(t, server, vaultEvents, owner).StatusCode)
	assert.Equal(t, http.StatusOK, openStream(t, server, "/account/v1/events", second).StatusCode)
	assert.Equal(t, http.StatusServiceUnavailable, openStream(t, server, "/account/v1/events", third).StatusCode)
}

func eventTypes(reader *sseReader) map[string]string {
	seen := map[string]string{}
	for {
		event, err := reader.next(100 * time.Millisecond)
		if err != nil {
			return seen
		}
		seen[event.EventType] = event.Data
	}
}

func TestAccountEventsReachOnlyWhoIsConcerned(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	owner, member, stranger := stack.session("owner@example.com"), stack.session("member@example.com"), stack.session("stranger@example.com")
	teamID := createTeam(t, stack, owner, "Studio")
	server := httptest.NewServer(stack.handler)
	t.Cleanup(server.Close)
	ownerEvents, memberEvents, strangerEvents := openAccountEvents(t, server, owner), openAccountEvents(t, server, member), openAccountEvents(t, server, stranger)
	teamChanged := map[string]string{"team_changed": `{"team_id":"` + teamID + `"}`}

	invite := inviteToTeam(t, stack, owner, teamID, map[string]any{"invitee_email": "member@example.com"})
	assert.Equal(t, teamChanged, eventTypes(ownerEvents))
	assert.Empty(t, eventTypes(memberEvents), "without mail there are no invites by email to list")

	rec := stack.json(http.MethodPost, "/teams/v1/invites/accept", map[string]any{"token": invite["invite_token"]}, member)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, teamChanged, eventTypes(ownerEvents))
	joined := eventTypes(memberEvents)
	assert.Contains(t, joined, "teams_changed")
	assert.NotContains(t, joined, "invites_changed")

	createTeamVault(t, stack, owner, teamID, "Plans")
	assert.Equal(t, teamChanged, eventTypes(memberEvents))
	eventTypes(ownerEvents)

	members := decodeBody[[]map[string]any](t, stack.do(http.MethodGet, "/teams/v1/"+teamID+"/members/", nil, owner))
	for _, person := range members {
		if person["role"] == "member" {
			rec = stack.do(http.MethodDelete, "/teams/v1/"+teamID+"/members/"+person["user_id"].(string), nil, owner)
			require.Less(t, rec.Code, 300, rec.Body.String())
		}
	}
	assert.Equal(t, map[string]string{"teams_changed": "{}"}, eventTypes(memberEvents))
	assert.Equal(t, teamChanged, eventTypes(ownerEvents))

	rec = stack.do(http.MethodDelete, "/teams/v1/"+teamID, nil, owner)
	require.Less(t, rec.Code, 300, rec.Body.String())
	assert.Equal(t, map[string]string{"teams_changed": "{}"}, eventTypes(ownerEvents))
	assert.Empty(t, eventTypes(strangerEvents))
}
