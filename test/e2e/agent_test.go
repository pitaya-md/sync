//go:build e2e

package e2e

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"maps"
	"testing"

	"github.com/google/uuid"
)

func TestAgentAccessRevokedAcrossInstances(t *testing.T) {
	check := checker(t)
	owner := newUser(t, urlA, "Agent")
	vaultID := createVault(t, owner, "Agent")
	auth := make([]byte, 32)
	_, err := rand.Read(auth)
	check("auth bytes", err == nil, err)
	sum := sha256.Sum256(auth)
	pub := make([]byte, 32)
	_, err = rand.Read(pub)
	check("public key bytes", err == nil, err)
	id := uuid.NewString()
	status, body, _ := owner.do("POST", "/vaults/v1/"+vaultID+"/agents/", map[string]any{
		"id": id, "name": "Claude", "folders": []string{}, "memory_folder": "Memory/",
		"auth_hash":           base64.StdEncoding.EncodeToString(sum[:]),
		"public_key":          base64.StdEncoding.EncodeToString(pub),
		"encrypted_vault_key": base64.StdEncoding.EncodeToString([]byte("sealed")),
	})
	check("create agent access", status == 201, status, string(body))

	status, body, _ = call(urlA, "POST", "/auth/v1/agent-token", map[string]string{
		"id": id, "auth": base64.RawURLEncoding.EncodeToString(auth),
	}, nil)
	check("exchange agent token", status == 200, status, string(body))
	token, _ := jsonMap(body)["access_token"].(string)
	headers := map[string]string{"Authorization": "Bearer " + token, "X-Device-ID": id}
	status, _, _ = call(urlB, "GET", "/sync/v1/vaults/"+vaultID+"/files/list", nil, headers)
	check("agent lists on the other instance", status == 200, status)

	status, _, _ = owner.do("DELETE", "/vaults/v1/"+vaultID+"/agents/"+id, nil)
	check("revoke agent access", status == 204, status)
	status, body, _ = call(urlB, "GET", "/sync/v1/vaults/"+vaultID+"/files/list", nil, headers)
	check("revoked token fails on the other instance", status == 401, status, string(body))
}

func TestAgentOpensManagedVault(t *testing.T) {
	check := checker(t)
	owner := newUser(t, urlA, "ManagedAgent")
	status, body, _ := owner.do("POST", "/vaults/v1/", map[string]string{"name": "Managed agent " + runID, "encryption_mode": "managed"})
	check("create managed vault", status == 201, status, string(body))
	vaultID := jsonMap(body)["id"].(string)
	status, body, _ = owner.do("GET", "/vaults/v1/"+vaultID+"/keys/me", nil)
	check("owner key", status == 200, status, string(body))
	key := jsonMap(body)["encrypted_key"]

	auth := make([]byte, 32)
	_, err := rand.Read(auth)
	check("auth bytes", err == nil, err)
	sum := sha256.Sum256(auth)
	id := uuid.NewString()
	access := map[string]any{
		"id": id, "name": "Claude", "folders": []string{"Projects/"}, "memory_folder": "Memory/",
		"auth_hash":  base64.StdEncoding.EncodeToString(sum[:]),
		"public_key": base64.StdEncoding.EncodeToString(make([]byte, 32)),
	}
	status, body, _ = owner.do("POST", "/vaults/v1/"+vaultID+"/agents/", access)
	check("create agent access", status == 201, status, string(body))
	status, body, _ = owner.do("POST", "/vaults/v1/"+vaultID+"/agents/", access)
	check("repeat the same access", status == 200, status, string(body))

	status, body, _ = call(urlA, "POST", "/auth/v1/agent-token", map[string]string{
		"id": id, "auth": base64.RawURLEncoding.EncodeToString(auth),
	}, nil)
	check("exchange agent token", status == 200, status, string(body))
	check("agent gets the vault key", jsonMap(body)["encrypted_vault_key"] == key, string(body))
}

func TestAgentEditsAcrossInstances(t *testing.T) {
	check := checker(t)
	owner := newUser(t, urlA, "EditingAgent")
	vaultID := createVault(t, owner, "Editing agent")
	auth := make([]byte, 32)
	_, err := rand.Read(auth)
	check("auth bytes", err == nil, err)
	sum := sha256.Sum256(auth)
	id := uuid.NewString()
	status, body, _ := owner.do("POST", "/vaults/v1/"+vaultID+"/agents/", map[string]any{
		"id": id, "name": "Claude", "mode": "edit", "all_folders": true, "folders": []string{}, "memory_folder": "Memory/",
		"auth_hash":           base64.StdEncoding.EncodeToString(sum[:]),
		"public_key":          base64.StdEncoding.EncodeToString(make([]byte, 32)),
		"encrypted_vault_key": base64.StdEncoding.EncodeToString([]byte("sealed")),
	})
	check("create editing access", status == 201, status, string(body))
	status, body, _ = call(urlA, "POST", "/auth/v1/agent-token", map[string]string{
		"id": id, "auth": base64.RawURLEncoding.EncodeToString(auth),
	}, nil)
	check("exchange agent token", status == 200, status, string(body))
	token, _ := jsonMap(body)["access_token"].(string)
	files := "/sync/v1/vaults/" + vaultID + "/files"
	agent := func(server, method, path string, payload any, extra map[string]string) (int, []byte) {
		headers := map[string]string{"Authorization": "Bearer " + token, "X-Device-ID": id}
		maps.Copy(headers, extra)
		status, body, _ := call(server, method, path, payload, headers)
		return status, body
	}
	upload := func(server, path, base, content string) (int, []byte) {
		return agent(server, "POST", files, []byte(content), map[string]string{
			"Content-Type": "application/octet-stream", "X-File-Path": path, "X-Base-Version": base, "X-Local-Hash": "sha256:" + content,
		})
	}

	status, body = upload(urlA, "Aulas/a.md", "0", "one")
	check("agent creates a note", status == 201, status, string(body))
	codes := make(chan int, 2)
	for _, write := range []struct{ server, content string }{{urlA, "left"}, {urlB, "right"}} {
		go func() {
			status, _ := upload(write.server, "Aulas/a.md", "1", write.content)
			codes <- status
		}()
	}
	first, second := <-codes, <-codes
	check("only one of two writes at once is kept", min(first, second) == 201 && max(first, second) == 409, first, second)

	status, body = agent(urlB, "POST", files+"/rename", map[string]any{"old_path": "Aulas/a.md", "new_path": "Projetos/a.md", "base_version": 2}, nil)
	check("agent moves a note", status == 200, status, string(body))
	status, body = upload(urlA, "projetos/b.md", "0", "x")
	check("a folder that differs by case is refused", status == 409, status, string(body))

	status, body, _ = owner.do("PATCH", "/vaults/v1/"+vaultID+"/agents/"+id, map[string]any{"mode": "read"})
	check("change the access", status == 200, status, string(body))
	status, body = agent(urlB, "DELETE", files+"?path=Projetos/a.md", nil, map[string]string{"X-Base-Version": "3"})
	check("the change holds on the other instance", status == 403, status, string(body))
}
