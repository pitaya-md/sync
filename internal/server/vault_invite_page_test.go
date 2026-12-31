package server_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVaultInvitePageOpensTheAppOnThisServer(t *testing.T) {
	const publicURL = "https://sync.example.com"
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off", "PITAYA_SERVER_PUBLIC_URL": publicURL})
	owner := stack.session("owner@example.com")
	rec := stack.json(http.MethodPost, "/vaults/v1/", map[string]string{"name": "Studio", "encryption_mode": "managed"}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	vaultID := decodeBody[map[string]any](t, rec)["id"].(string)
	rec = stack.json(http.MethodPost, "/vaults/v1/"+vaultID+"/invites/", map[string]string{"invitee_email": "guest@example.com", "role": "editor"}, owner)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	invite := decodeBody[map[string]any](t, rec)
	token := invite["invite_token"].(string)

	page := stack.do(http.MethodGet, "/invite/"+token, nil, nil)
	require.Equal(t, http.StatusOK, page.Code)
	opened := "://invite/" + token + "?server=" + url.QueryEscape(publicURL)
	assert.Contains(t, page.Body.String(), `href="pitaya`+opened+`" data-keep-hash data-opens-app`)
	assert.Contains(t, page.Body.String(), `href="pitaya-preview`+opened+`" data-keep-hash`)
	assert.Contains(t, page.Body.String(), `value="`+invite["invite_url"].(string)+`"`)
	assert.Contains(t, page.Body.String(), `action="/invite/`+token+`/decline"`)
}
