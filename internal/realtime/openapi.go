package realtime

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

type vaultPath struct {
	VaultID string `path:"vaultID"`
}

type collabQuery struct {
	VaultID string `path:"vaultID"`
	Path    string `query:"path"`
	Ticket  string `query:"ticket"`
	Frames  string `query:"frames"`
}

type peersQuery struct {
	VaultID string `path:"vaultID"`
	Path    string `query:"path"`
}

type collabPeersResponse struct {
	VaultID   string       `json:"vault_id"`
	FilePath  string       `json:"file_path"`
	PeerCount int          `json:"peer_count"`
	PeerIDs   []string     `json:"peer_ids"`
	Peers     []collabPeer `json:"peers"`
}

func RegisterOpenAPI(api huma.API) {
	events := apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/events", "streamEvents", "Realtime", "Server-Sent Events stream of vault changes", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500, 503)
	events.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Event stream", "text/event-stream", &huma.Schema{Type: "string"})}
	apidocs.Document[vaultPath, struct{}](api, events)

	accountEvents := apidocs.Op(http.MethodGet, "/account/v1/events", "streamAccountEvents", "Realtime", "Server-Sent Events stream of team and invite changes", true, http.StatusOK, 401, 402, 403, 429, 500, 503)
	accountEvents.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Event stream", "text/event-stream", &huma.Schema{Type: "string"})}
	apidocs.Document[struct{}, struct{}](api, accountEvents)

	collab := apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/collab", "collabConnect", "Collab", "WebSocket for real-time co-editing", false, http.StatusSwitchingProtocols, 400, 401, 403, 404, 429, 500, 503)
	collab.Responses = map[string]*huma.Response{"101": {Description: "Switching Protocols"}}
	collab.Extensions = map[string]any{"x-message": map[string]any{"$ref": "#/components/schemas/CollabMessage"}}
	apidocs.Document[collabQuery, struct{}](api, collab)

	type ticketInput struct {
		VaultID string `path:"vaultID"`
		Body    createCollabTicketRequest
	}
	apidocs.Document[ticketInput, apidocs.Body[createCollabTicketResponse]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/collab/tickets", "createCollabTicket", "Collab", "Create a collab WebSocket ticket", true, http.StatusCreated, 400, 401, 402, 403, 404, 413, 429, 500))
	apidocs.Document[peersQuery, apidocs.Body[collabPeersResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/collab/peers", "getCollabPeers", "Collab", "Peers editing a file", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))
	apidocs.Document[vaultPath, apidocs.Body[[]filePresence]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/presence", "getVaultPresence", "Collab", "Who is editing which file", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))

	apidocs.AddSchema(api, collabMessage{}, "CollabMessage")
}
