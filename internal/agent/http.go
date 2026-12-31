package agent

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type Handler struct {
	agents *Service
}

func NewHandler(agents *Service) *Handler {
	return &Handler{agents: agents}
}

type agentCreateRequest struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Mode              string   `json:"mode,omitempty"`
	AllFolders        bool     `json:"all_folders,omitempty"`
	Folders           []string `json:"folders"`
	MemoryFolder      string   `json:"memory_folder"`
	AuthHash          string   `json:"auth_hash"`
	PublicKey         string   `json:"public_key"`
	EncryptedVaultKey string   `json:"encrypted_vault_key"`
}

type agentUpdateRequest struct {
	Name         *string   `json:"name,omitempty"`
	Mode         *string   `json:"mode,omitempty"`
	AllFolders   *bool     `json:"all_folders,omitempty"`
	Folders      *[]string `json:"folders,omitempty"`
	MemoryFolder *string   `json:"memory_folder,omitempty"`
}

type agentAccessResponse struct {
	ID           string   `json:"id"`
	VaultID      string   `json:"vault_id"`
	Name         string   `json:"name"`
	Mode         string   `json:"mode"`
	AllFolders   bool     `json:"all_folders"`
	Folders      []string `json:"folders"`
	MemoryFolder string   `json:"memory_folder"`
	CreatedBy    string   `json:"created_by"`
	CreatedAt    string   `json:"created_at"`
	LastUsedAt   *string  `json:"last_used_at"`
	ChangedAt    *string  `json:"changed_at"`
}

type agentRunResponse struct {
	Start         string `json:"start"`
	BeforeVersion *int   `json:"before_version"`
	FirstVersion  int    `json:"first_version"`
	LastVersion   int    `json:"last_version"`
}

type agentChangeResponse struct {
	Path           string             `json:"path"`
	Version        int                `json:"version"`
	Deleted        bool               `json:"deleted"`
	DeletedByAgent bool               `json:"deleted_by_agent"`
	MovedFrom      *string            `json:"moved_from"`
	ChangedAt      string             `json:"changed_at"`
	Runs           []agentRunResponse `json:"runs"`
}

type agentChangesResponse struct {
	Changes    []agentChangeResponse `json:"changes"`
	NextCursor *string               `json:"next_cursor"`
}

type agentTokenRequest struct {
	ID   string `json:"id"`
	Auth string `json:"auth"`
}

type agentTokenResponse struct {
	AccessToken       string   `json:"access_token"`
	ExpiresIn         int      `json:"expires_in"`
	VaultID           string   `json:"vault_id"`
	Mode              string   `json:"mode"`
	AllFolders        bool     `json:"all_folders"`
	Folders           []string `json:"folders"`
	MemoryFolder      string   `json:"memory_folder"`
	EncryptedVaultKey string   `json:"encrypted_vault_key"`
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}
	var req agentCreateRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	id, err := uuid.Parse(req.ID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid input")
		return
	}
	authHash, err := base64.StdEncoding.DecodeString(req.AuthHash)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid input")
		return
	}
	publicKey, err := base64.StdEncoding.DecodeString(req.PublicKey)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid input")
		return
	}
	sealed, err := base64.StdEncoding.DecodeString(req.EncryptedVaultKey)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid input")
		return
	}
	if req.Folders == nil {
		req.Folders = []string{}
	}
	mode := domain.AgentModeRead
	if req.Mode != "" {
		mode = domain.AgentMode(req.Mode)
	}
	access, created, err := h.agents.Create(r.Context(), CreateInput{
		ID: id, VaultID: vaultID, UserID: claims.UserID, Name: req.Name, Mode: mode, AllFolders: req.AllFolders, Folders: req.Folders,
		MemoryFolder: req.MemoryFolder, AuthHash: authHash, PublicKey: publicKey, EncryptedVaultKey: sealed,
	})
	if err != nil {
		writeAgentError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, toResponse(access))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}
	accesses, err := h.agents.List(r.Context(), vaultID, claims.UserID)
	if err != nil {
		writeAgentError(w, err)
		return
	}
	out := make([]agentAccessResponse, 0, len(accesses))
	for i := range accesses {
		out = append(out, toResponse(&accesses[i]))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}
	accessID, err := uuid.Parse(chi.URLParam(r, "agentID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	var req agentUpdateRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	input := UpdateInput{
		ID: accessID, VaultID: vaultID, UserID: claims.UserID,
		Name: req.Name, AllFolders: req.AllFolders, Folders: req.Folders, MemoryFolder: req.MemoryFolder,
	}
	if req.Mode != nil {
		mode := domain.AgentMode(*req.Mode)
		input.Mode = &mode
	}
	access, err := h.agents.Update(r.Context(), input)
	if err != nil {
		writeAgentError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(access))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}
	accessID, err := uuid.Parse(chi.URLParam(r, "agentID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	if err := h.agents.Revoke(r.Context(), vaultID, claims.UserID, accessID); err != nil {
		writeAgentError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Changes(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}
	accessID, err := uuid.Parse(chi.URLParam(r, "agentID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil || limit < 1 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid limit")
			return
		}
	}
	page, err := h.agents.Changes(r.Context(), ChangesInput{
		VaultID: vaultID, UserID: claims.UserID, AccessID: accessID, After: r.URL.Query().Get("cursor"), Limit: limit,
	})
	if err != nil {
		writeAgentError(w, err)
		return
	}
	out := agentChangesResponse{Changes: make([]agentChangeResponse, 0, len(page.Changes))}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	for _, change := range page.Changes {
		out.Changes = append(out.Changes, toChangeResponse(change))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func toChangeResponse(change domain.AgentChange) agentChangeResponse {
	out := agentChangeResponse{
		Path: change.FilePath, Version: change.Version, Deleted: change.Deleted, DeletedByAgent: change.DeletedByAgent,
		ChangedAt: change.ChangedAt.UTC().Format(time.RFC3339), Runs: make([]agentRunResponse, 0, len(change.Runs)),
	}
	if change.MovedFrom != "" {
		out.MovedFrom = &change.MovedFrom
	}
	for _, run := range change.Runs {
		answer := agentRunResponse{Start: string(run.Start), FirstVersion: run.FirstVersion, LastVersion: run.LastVersion}
		if run.Start == domain.RunStartChanged {
			answer.BeforeVersion = &run.BeforeVersion
		}
		out.Runs = append(out.Runs, answer)
	}
	return out
}

func (h *Handler) Exchange(w http.ResponseWriter, r *http.Request) {
	var req agentTokenRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	id, err := uuid.Parse(req.ID)
	if err != nil {
		httpx.WriteErrorWithCode(w, http.StatusUnauthorized, "agent access invalid", "agent_access_invalid")
		return
	}
	auth, err := base64.RawURLEncoding.DecodeString(req.Auth)
	if err != nil || len(auth) != 32 {
		httpx.WriteErrorWithCode(w, http.StatusUnauthorized, "agent access invalid", "agent_access_invalid")
		return
	}
	result, err := h.agents.Exchange(r.Context(), id, auth)
	if err != nil {
		writeAgentError(w, err)
		return
	}
	folders := result.Folders
	if folders == nil {
		folders = []string{}
	}
	httpx.WriteJSON(w, http.StatusOK, agentTokenResponse{
		AccessToken: result.AccessToken, ExpiresIn: result.ExpiresIn, VaultID: result.VaultID.String(),
		Mode: string(result.Mode), AllFolders: result.AllFolders,
		Folders: folders, MemoryFolder: result.MemoryFolder,
		EncryptedVaultKey: base64.StdEncoding.EncodeToString(result.EncryptedVaultKey),
	})
}

func toResponse(access *domain.AgentAccess) agentAccessResponse {
	folders := access.Folders
	if folders == nil {
		folders = []string{}
	}
	resp := agentAccessResponse{
		ID: access.ID.String(), VaultID: access.VaultID.String(), Name: access.Name,
		Mode: string(access.Mode), AllFolders: access.AllFolders, Folders: folders,
		MemoryFolder: access.MemoryFolder, CreatedBy: access.CreatedBy.String(),
		CreatedAt: access.CreatedAt.UTC().Format(time.RFC3339),
	}
	if access.LastUsedAt != nil {
		formatted := access.LastUsedAt.UTC().Format(time.RFC3339)
		resp.LastUsedAt = &formatted
	}
	if access.ChangedAt != nil {
		formatted := access.ChangedAt.UTC().Format(time.RFC3339)
		resp.ChangedAt = &formatted
	}
	return resp
}

func writeAgentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "invalid input")
	case errors.Is(err, domain.ErrVaultAccessDenied):
		httpx.WriteErrorWithCode(w, http.StatusForbidden, "vault access denied", "vault_access_denied")
	case errors.Is(err, domain.ErrInsufficientRole):
		httpx.WriteErrorWithCode(w, http.StatusForbidden, "insufficient permissions", "insufficient_role")
	case errors.Is(err, domain.ErrLimitReached):
		httpx.WriteErrorWithCode(w, http.StatusForbidden, "account limit reached", "limit_reached")
	case errors.Is(err, domain.ErrAlreadyExists):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "already exists", "already_exists")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not found")
	case errors.Is(err, domain.ErrAgentAccessInvalid):
		httpx.WriteErrorWithCode(w, http.StatusUnauthorized, "agent access invalid", "agent_access_invalid")
	case errors.Is(err, domain.ErrFeatureDisabled):
		httpx.WriteErrorWithCode(w, http.StatusNotFound, "feature disabled on this server", "feature_disabled")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
	}
}

type Route struct {
	VaultID string
	Allowed bool
	Writes  bool
	Edits   bool
}

func RouteFor(method, path string) Route {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 5 || parts[0] != "sync" || parts[1] != "v1" || parts[2] != "vaults" {
		return Route{}
	}
	route := Route{VaultID: parts[3], Allowed: true}
	switch method + " " + strings.Join(parts[4:], "/") {
	case "GET files/list", "POST files/batch", "GET files", "GET files/info", "GET files/deltas", "GET changes":
		return route
	case "POST files":
		route.Writes = true
		return route
	case "DELETE files", "POST files/rename":
		route.Writes, route.Edits = true, true
		return route
	default:
		return Route{}
	}
}
