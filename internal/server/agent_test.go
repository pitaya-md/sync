package server_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func random32(t *testing.T) []byte {
	t.Helper()
	buf := make([]byte, 32)
	_, err := rand.Read(buf)
	require.NoError(t, err)
	return buf
}

func createAgent(t *testing.T, stack *stackClient, headers map[string]string, vaultID string, auth []byte, changes ...map[string]any) (string, map[string]any, map[string]any) {
	t.Helper()
	id := uuid.NewString()
	sum := sha256.Sum256(auth)
	body := map[string]any{
		"id": id, "name": "Claude Code na web", "folders": []string{"Aulas/"}, "memory_folder": "Memory/",
		"auth_hash":           base64.StdEncoding.EncodeToString(sum[:]),
		"public_key":          base64.StdEncoding.EncodeToString(random32(t)),
		"encrypted_vault_key": base64.StdEncoding.EncodeToString([]byte("sealed-key")),
	}
	for _, change := range changes {
		maps.Copy(body, change)
	}
	rec := stack.json(http.MethodPost, "/vaults/v1/"+vaultID+"/agents/", body, headers)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var out map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return id, out, body
}

func exchangeAgent(t *testing.T, stack *stackClient, id string, auth []byte) map[string]string {
	t.Helper()
	rec := stack.json(http.MethodPost, "/auth/v1/agent-token", map[string]string{
		"id": id, "auth": base64.RawURLEncoding.EncodeToString(auth),
	}, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var out struct {
		AccessToken string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return map[string]string{"Authorization": "Bearer " + out.AccessToken, "X-Device-ID": id}
}

func TestAgentMemoryWriteAndScope(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-owner@example.com")
	vaultID := stack.vault(headers)

	upload := func(path string, body []byte, base string) *httptest.ResponseRecorder {
		h := map[string]string{}
		for k, v := range headers {
			h[k] = v
		}
		h["Content-Type"] = "application/octet-stream"
		h["X-File-Path"] = path
		h["X-Local-Hash"] = "sha256:abcd"
		h["Content-Length"] = "1"
		if base != "" {
			h["X-Base-Version"] = base
		}
		return stack.do(http.MethodPost, "/sync/v1/vaults/"+vaultID+"/files", bytes.NewReader(body), h)
	}
	require.Equal(t, http.StatusCreated, upload("Aulas/nota.md", []byte("aula"), "0").Code)
	require.Equal(t, http.StatusCreated, upload("Outra/secreta.md", []byte("segredo"), "0").Code)

	auth := random32(t)
	id, created, body := createAgent(t, stack, headers, vaultID, auth)
	assert.Equal(t, "Memory/", created["memory_folder"])

	again := stack.json(http.MethodPost, "/vaults/v1/"+vaultID+"/agents/", body, headers)
	assert.Equal(t, http.StatusOK, again.Code, again.Body.String())

	agentHeaders := exchangeAgent(t, stack, id, auth)
	rec := stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files/list", nil, agentHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "Aulas/nota.md")
	assert.NotContains(t, rec.Body.String(), "Outra/secreta.md")

	rec = stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files?path=Outra/secreta.md", nil, agentHeaders)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	write := func(path, base string, body []byte) *httptest.ResponseRecorder {
		h := map[string]string{}
		for k, v := range agentHeaders {
			h[k] = v
		}
		h["Content-Type"] = "application/octet-stream"
		h["X-File-Path"] = path
		h["X-Local-Hash"] = "sha256:" + base64.RawURLEncoding.EncodeToString(body)
		h["Content-Length"] = strconv.Itoa(len(body))
		if base != "" {
			h["X-Base-Version"] = base
		}
		return stack.do(http.MethodPost, "/sync/v1/vaults/"+vaultID+"/files", bytes.NewReader(body), h)
	}
	assert.Equal(t, http.StatusForbidden, write("Aulas/nota.md", "1", []byte("x")).Code)
	assert.Equal(t, http.StatusBadRequest, write("Memory/nota.md", "", []byte("x")).Code)
	assert.Equal(t, http.StatusForbidden, write("Memory/nota.txt", "0", []byte("x")).Code)
	createdWrite := write("Memory/nota.md", "0", []byte("memoria"))
	require.Equal(t, http.StatusCreated, createdWrite.Code, createdWrite.Body.String())

	rec = stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files?path=Memory/nota.md", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "memoria", rec.Body.String())

	assert.Equal(t, http.StatusConflict, write("Memory/nota.md", "0", []byte("outra")).Code)

	rec = stack.do(http.MethodGet, "/devices/v1/", nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), id)

	login := stack.json(http.MethodPost, "/auth/v1/login", map[string]string{
		"email": "agent-owner@example.com", "password": "password123", "device_id": id, "device_name": "x", "device_type": "desktop",
	}, nil)
	assert.Equal(t, http.StatusConflict, login.Code)
	assert.Contains(t, login.Body.String(), "device_conflict")
}

func TestAgentTokenRejectedOutsideAllowedRoutes(t *testing.T) {
	for _, mode := range []string{"read", "edit"} {
		t.Run(mode, func(t *testing.T) { assertAgentRoutes(t, mode) })
	}
}

func assertAgentRoutes(t *testing.T, mode string) {
	t.Helper()
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-routes@example.com")
	vaultID := stack.vault(headers)
	auth := random32(t)
	id, _, _ := createAgent(t, stack, headers, vaultID, auth, map[string]any{"mode": mode})
	agentHeaders := exchangeAgent(t, stack, id, auth)

	allowed := map[string]bool{
		"GET /sync/v1/vaults/{vaultID}/files/list":   true,
		"POST /sync/v1/vaults/{vaultID}/files/batch": true,
		"GET /sync/v1/vaults/{vaultID}/files":        true,
		"GET /sync/v1/vaults/{vaultID}/files/deltas": true,
		"GET /sync/v1/vaults/{vaultID}/changes":      true,
		"POST /sync/v1/vaults/{vaultID}/files":       true,
		"GET /sync/v1/vaults/{vaultID}/files/info":   true,
	}
	if mode == "edit" {
		allowed["DELETE /sync/v1/vaults/{vaultID}/files"] = true
		allowed["POST /sync/v1/vaults/{vaultID}/files/rename"] = true
	}
	require.NoError(t, chi.Walk(stack.handler.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if allowed[method+" "+route] {
			return nil
		}
		path := strings.ReplaceAll(route, "{vaultID}", vaultID)
		path = strings.ReplaceAll(path, "{agentID}", id)
		path = strings.ReplaceAll(path, "{deviceID}", id)
		path = strings.ReplaceAll(path, "{userID}", uuid.NewString())
		path = strings.ReplaceAll(path, "{shareID}", "share")
		path = strings.ReplaceAll(path, "{templateID}", uuid.NewString())
		path = strings.ReplaceAll(path, "{groupID}", uuid.NewString())
		path = strings.ReplaceAll(path, "{inviteID}", uuid.NewString())
		path = strings.ReplaceAll(path, "{id}", "id")
		path = strings.ReplaceAll(path, "{token}", "token")
		path = strings.ReplaceAll(path, "{slug}", "slug")
		path = strings.ReplaceAll(path, "{file}", "file")
		path = strings.ReplaceAll(path, "*", "x")
		reqHeaders := map[string]string{}
		for k, v := range agentHeaders {
			reqHeaders[k] = v
		}
		rec := stack.do(method, path, nil, reqHeaders)
		if route == "/sync/v1/vaults/{vaultID}/collab" {
			return nil
		}
		if !strings.HasPrefix(route, "/vaults/") && !strings.HasPrefix(route, "/sync/") && !strings.HasPrefix(route, "/account/v1/me") && route != "/account/v1/overview" && !strings.HasPrefix(route, "/devices/") && !strings.HasPrefix(route, "/users/") && !strings.HasPrefix(route, "/subscription/") && route != "/auth/v1/logout" {
			return nil
		}
		assert.Equal(t, http.StatusForbidden, rec.Code, method+" "+route+" "+rec.Body.String())
		assert.Contains(t, rec.Body.String(), "agent_not_allowed", method+" "+route)
		return nil
	}))
}

func TestAgentConcurrentExchangeAndRevoke(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-revoke@example.com")
	vaultID := stack.vault(headers)
	auth := random32(t)
	id, _, _ := createAgent(t, stack, headers, vaultID, auth)

	var wg sync.WaitGroup
	codes := make([]int, 10)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := stack.json(http.MethodPost, "/auth/v1/agent-token", map[string]string{
				"id": id, "auth": base64.RawURLEncoding.EncodeToString(auth),
			}, nil)
			codes[i] = rec.Code
		}(i)
	}
	wg.Wait()
	for _, code := range codes {
		assert.Equal(t, http.StatusOK, code)
	}

	agentHeaders := exchangeAgent(t, stack, id, auth)
	rec := stack.do(http.MethodDelete, "/vaults/v1/"+vaultID+"/agents/"+id, nil, headers)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	rec = stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files/list", nil, agentHeaders)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	rec = stack.do(http.MethodDelete, "/vaults/v1/"+vaultID+"/agents/"+id, nil, headers)
	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestAgentKeepsItsFoldersWhenANoteLeavesThem(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-move@example.com")
	vaultID := stack.vault(headers)
	for _, path := range []string{"Aulas/a.md", "Aulas/b.md", "Privado/c.md"} {
		upload := map[string]string{"X-File-Path": path, "X-Local-Hash": "sha256:" + path, "Content-Type": "application/octet-stream"}
		for name, value := range headers {
			upload[name] = value
		}
		rec := stack.do(http.MethodPost, "/sync/v1/vaults/"+vaultID+"/files", strings.NewReader(path), upload)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	}
	auth := random32(t)
	id, _, _ := createAgent(t, stack, headers, vaultID, auth)
	agentHeaders := exchangeAgent(t, stack, id, auth)

	rec := stack.json(http.MethodPost, "/sync/v1/vaults/"+vaultID+"/files/rename", map[string]string{
		"old_path": "Aulas/a.md", "new_path": "Privado/a.md",
	}, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = stack.do(http.MethodGet, "/sync/v1/vaults/"+vaultID+"/files/list", nil, agentHeaders)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "Aulas/b.md")
	assert.NotContains(t, rec.Body.String(), "Privado/")
}

type agentFiles struct {
	t       *testing.T
	stack   *stackClient
	vaultID string
	headers map[string]string
}

func (f agentFiles) write(path, base, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	headers := maps.Clone(f.headers)
	headers["Content-Type"] = "application/octet-stream"
	headers["X-File-Path"] = path
	headers["X-Local-Hash"] = "sha256:" + base64.RawURLEncoding.EncodeToString([]byte(body))
	if base != "" {
		headers["X-Base-Version"] = base
	}
	return f.stack.do(http.MethodPost, "/sync/v1/vaults/"+f.vaultID+"/files", strings.NewReader(body), headers)
}

func (f agentFiles) list() string {
	f.t.Helper()
	rec := f.stack.do(http.MethodGet, "/sync/v1/vaults/"+f.vaultID+"/files/list", nil, f.headers)
	require.Equal(f.t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.String()
}

func (f agentFiles) rename(from, to string, base any) *httptest.ResponseRecorder {
	f.t.Helper()
	body := map[string]any{"old_path": from, "new_path": to}
	if base != nil {
		body["base_version"] = base
	}
	return f.stack.json(http.MethodPost, "/sync/v1/vaults/"+f.vaultID+"/files/rename", body, f.headers)
}

func (f agentFiles) remove(path, base string) *httptest.ResponseRecorder {
	f.t.Helper()
	headers := maps.Clone(f.headers)
	if base != "" {
		headers["X-Base-Version"] = base
	}
	return f.stack.do(http.MethodDelete, "/sync/v1/vaults/"+f.vaultID+"/files?path="+path, nil, headers)
}

func TestAgentEditsNotesOfTheWholeVault(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-edit@example.com")
	vaultID := stack.vault(headers)
	owner := agentFiles{t, stack, vaultID, headers}
	for _, path := range []string{"solta.md", "Aulas/a.md", "Aulas/foto.png", ".pitaya/inbox.md", ".pitaya/comments/Aulas/a.md.json", "Aulas/.oculta/c.md"} {
		require.Equal(t, http.StatusCreated, owner.write(path, "0", "conteudo "+path).Code, path)
	}
	auth := random32(t)
	id, created, _ := createAgent(t, stack, headers, vaultID, auth, map[string]any{"mode": "edit", "all_folders": true, "folders": []string{}})
	assert.Equal(t, "edit", created["mode"])
	agent := agentFiles{t, stack, vaultID, exchangeAgent(t, stack, id, auth)}

	list := agent.list()
	assert.Contains(t, list, "solta.md")
	assert.Contains(t, list, "Aulas/a.md")
	assert.NotContains(t, list, ".pitaya")
	assert.NotContains(t, list, ".oculta")

	assert.Equal(t, http.StatusForbidden, agent.write(".pitaya/inbox.md", "1", "x").Code)
	assert.Equal(t, http.StatusForbidden, agent.write("Aulas/../fora.md", "0", "x").Code)
	assert.Equal(t, http.StatusForbidden, agent.write("Aulas/foto.png", "1", "x").Code)
	assert.Equal(t, http.StatusBadRequest, agent.write("solta.md", "", "x").Code)
	assert.Equal(t, http.StatusConflict, agent.write("solta.md", "0", "x").Code)
	assert.Equal(t, http.StatusConflict, agent.write("nova.md", "3", "x").Code)
	assert.Equal(t, http.StatusConflict, agent.write("aulas/nova.md", "0", "x").Code)
	assert.Equal(t, http.StatusConflict, agent.write("Solta.md", "0", "x").Code)
	assert.Equal(t, http.StatusRequestEntityTooLarge, agent.write("solta.md", "1", strings.Repeat("x", 1<<20+1)).Code)
	require.Equal(t, http.StatusCreated, agent.write("solta.md", "1", "mudada").Code)

	assert.Equal(t, http.StatusBadRequest, agent.rename("Aulas/a.md", "Projetos/a.md", nil).Code)
	assert.Equal(t, http.StatusConflict, agent.rename("Aulas/a.md", "Projetos/a.md", 7).Code)
	assert.Equal(t, http.StatusForbidden, agent.rename("Aulas/a.md", ".pitaya/a.md", 1).Code)
	moved := agent.rename("Aulas/a.md", "Projetos/a.md", 1)
	require.Equal(t, http.StatusOK, moved.Code, moved.Body.String())
	list = owner.list()
	assert.Contains(t, list, ".pitaya/comments/Projetos/a.md.json")
	assert.NotContains(t, list, ".pitaya/comments/Aulas/a.md.json")

	assert.Equal(t, http.StatusBadRequest, agent.remove("solta.md", "").Code)
	assert.Equal(t, http.StatusConflict, agent.remove("solta.md", "1").Code)
	require.Equal(t, http.StatusNoContent, agent.remove("solta.md", "2").Code)
	refused := agent.rename("Projetos/a.md", "solta.md", 2)
	assert.Equal(t, http.StatusConflict, refused.Code, "the versions of a deleted note must survive")
	assert.Contains(t, refused.Body.String(), "path_exists")
	require.Equal(t, http.StatusCreated, agent.write("solta.md", "0", "de novo").Code)
}

func TestChangingAnAgentAccessHoldsFromTheNextRequest(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-change@example.com")
	stranger := stack.session("agent-stranger@example.com")
	vaultID := stack.vault(headers)
	owner := agentFiles{t, stack, vaultID, headers}
	for _, path := range []string{"Aulas/a.md", "Projetos/b.md"} {
		require.Equal(t, http.StatusCreated, owner.write(path, "0", path).Code)
	}
	auth := random32(t)
	id, _, _ := createAgent(t, stack, headers, vaultID, auth)
	agent := agentFiles{t, stack, vaultID, exchangeAgent(t, stack, id, auth)}
	change := func(who map[string]string, body map[string]any) *httptest.ResponseRecorder {
		return stack.json(http.MethodPatch, "/vaults/v1/"+vaultID+"/agents/"+id, body, who)
	}

	assert.Equal(t, http.StatusForbidden, agent.write("Aulas/a.md", "1", "x").Code)
	assert.Equal(t, http.StatusForbidden, agent.remove("Aulas/a.md", "1").Code)
	assert.Equal(t, http.StatusForbidden, change(stranger, map[string]any{"mode": "edit"}).Code)
	assert.Equal(t, http.StatusForbidden, change(agent.headers, map[string]any{"mode": "edit"}).Code)
	assert.Equal(t, http.StatusBadRequest, change(headers, map[string]any{"mode": "all"}).Code)
	assert.Equal(t, http.StatusBadRequest, change(headers, map[string]any{"all_folders": true}).Code)
	assert.Equal(t, http.StatusBadRequest, change(headers, map[string]any{"all_folders": true, "folders": []string{"Aulas/"}}).Code)
	assert.Equal(t, http.StatusBadRequest, change(headers, map[string]any{"all_folders": false, "folders": []string{".pitaya/"}}).Code)

	rec := change(headers, map[string]any{"mode": "edit", "name": "Outro nome"})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"name":"Outro nome"`)
	assert.NotContains(t, rec.Body.String(), `"changed_at":null`)
	require.Equal(t, http.StatusCreated, agent.write("Aulas/a.md", "1", "mudada").Code)
	assert.Equal(t, http.StatusForbidden, agent.write("Projetos/b.md", "1", "x").Code)
	assert.Equal(t, http.StatusForbidden, agent.rename("Aulas/a.md", "Projetos/a.md", 2).Code)

	require.Equal(t, http.StatusOK, change(headers, map[string]any{"all_folders": false, "folders": []string{"Projetos/"}}).Code)
	list := agent.list()
	assert.Contains(t, list, "Projetos/b.md")
	assert.NotContains(t, list, "Aulas/")
}

func TestAgentDeletionsAreLimitedPerHour(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-limit@example.com")
	vaultID := stack.vault(headers)
	auth := random32(t)
	id, _, _ := createAgent(t, stack, headers, vaultID, auth, map[string]any{"mode": "edit"})
	agent := agentFiles{t, stack, vaultID, exchangeAgent(t, stack, id, auth)}
	for range 30 {
		require.Equal(t, http.StatusNotFound, agent.remove("Aulas/nada.md", "1").Code)
	}
	limited := agent.remove("Aulas/nada.md", "1")
	assert.Equal(t, http.StatusTooManyRequests, limited.Code)
	seconds, err := strconv.Atoi(limited.Header().Get("Retry-After"))
	require.NoError(t, err)
	assert.Greater(t, seconds, 3000)
	assert.Equal(t, http.StatusCreated, agent.write("Aulas/viva.md", "0", "x").Code)
}
