package agent

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

type agentVaultPath struct {
	VaultID string `path:"vaultID"`
}

type agentCreateInput struct {
	VaultID string `path:"vaultID"`
	Body    agentCreateRequest
}

type agentPath struct {
	VaultID string `path:"vaultID"`
	AgentID string `path:"agentID"`
}

type agentUpdateInput struct {
	VaultID string `path:"vaultID"`
	AgentID string `path:"agentID"`
	Body    agentUpdateRequest
}

type agentChangesInput struct {
	VaultID string `path:"vaultID"`
	AgentID string `path:"agentID"`
	Cursor  string `query:"cursor"`
	Limit   int    `query:"limit"`
}

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[agentCreateInput, apidocs.Body[agentAccessResponse]](api, apidocs.Op(http.MethodPost, "/vaults/v1/{vaultID}/agents/", "createAgentAccess", "Agents", "Create a vault agent access", true, http.StatusCreated, 400, 401, 403, 409, 429, 500))
	apidocs.Document[agentVaultPath, apidocs.Body[[]agentAccessResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/agents/", "listAgentAccess", "Agents", "List vault agent accesses", true, http.StatusOK, 400, 401, 403, 429, 500))
	apidocs.Document[agentUpdateInput, apidocs.Body[agentAccessResponse]](api, apidocs.Op(http.MethodPatch, "/vaults/v1/{vaultID}/agents/{agentID}", "updateAgentAccess", "Agents", "Change a vault agent access", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	apidocs.Document[agentChangesInput, apidocs.Body[agentChangesResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/agents/{agentID}/changes", "listAgentChanges", "Agents", "List the notes that an agent changed", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	apidocs.Document[agentPath, struct{}](api, apidocs.Op(http.MethodDelete, "/vaults/v1/{vaultID}/agents/{agentID}", "deleteAgentAccess", "Agents", "Revoke a vault agent access", true, http.StatusNoContent, 400, 401, 403, 404, 429, 500))
	apidocs.Document[apidocs.Body[agentTokenRequest], apidocs.Body[agentTokenResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/agent-token", "exchangeAgentToken", "Auth", "Exchange an agent secret for an access token", false, http.StatusOK, 400, 401, 404, 429, 500))
}
