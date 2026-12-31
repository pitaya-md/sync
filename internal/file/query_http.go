package file

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

func (h *Handler) GetFileInfo(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	filePath := r.URL.Query().Get("path")
	if filePath == "" {
		httpx.WriteError(w, http.StatusBadRequest, "missing path query parameter")
		return
	}

	info, err := h.files.GetFileInfo(r.Context(), claims.UserID, vaultID, filePath)
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, toFileInfoResponse(info))
}

func (h *Handler) GetVaultState(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	state, err := h.files.VaultState(r.Context(), claims.UserID, vaultID)
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, vaultStateResponse{
		VaultID:       state.VaultID.String(),
		LatestEventID: state.LatestEventID,
		FileCount:     state.FileCount,
		StateHash:     state.StateHash,
	})
}

func (h *Handler) ListFiles(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	query := r.URL.Query()
	limit := 0
	if raw := query.Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 0 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid limit query parameter")
			return
		}
	}
	includeDeleted := query.Get("include_deleted") == "true"
	after := query.Get("cursor")

	if after == "" {
		latest, scopeKey, err := h.files.LatestEventID(r.Context(), claims.UserID, vaultID)
		if err != nil {
			handleFileError(w, r, "", err)
			return
		}
		etag := listETag(latest, scopeKey, includeDeleted, limit)
		if r.Header.Get("If-None-Match") == etag {
			w.Header().Set("ETag", etag)
			w.Header().Set("X-Latest-Event-ID", strconv.FormatInt(latest, 10))
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	page, err := h.files.ListFilesPage(r.Context(), ListFilesInput{
		UserID:         claims.UserID,
		VaultID:        vaultID,
		IncludeDeleted: includeDeleted,
		After:          after,
		Limit:          limit,
	})
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	resp := make([]fileInfoResponse, 0, len(page.Files))
	for i := range page.Files {
		resp = append(resp, toFileInfoResponse(&page.Files[i]))
	}

	w.Header().Set("X-Latest-Event-ID", strconv.FormatInt(page.LatestEventID, 10))
	if after == "" {
		w.Header().Set("ETag", listETag(page.LatestEventID, page.ScopeKey, includeDeleted, limit))
	}
	if page.NextCursor != "" {
		w.Header().Set("X-Next-Cursor", page.NextCursor)
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func listETag(latestEventID int64, scopeKey string, includeDeleted bool, limit int) string {
	return fmt.Sprintf(`W/"files-%d-%s-%t-%d"`, latestEventID, scopeKey, includeDeleted, limit)
}

func (h *Handler) GetHistory(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	filePath := r.URL.Query().Get("path")
	if filePath == "" {
		httpx.WriteError(w, http.StatusBadRequest, "missing path query parameter")
		return
	}

	entries, err := h.files.GetHistory(r.Context(), claims.UserID, vaultID, filePath)
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	resp := make([]historyEntryResponse, 0, len(entries))
	for _, e := range entries {
		resp = append(resp, historyEntryResponse{
			SnapshotID:    e.SnapshotID.String(),
			Version:       e.Version,
			SizeBytes:     e.SizeBytes,
			Checksum:      e.Checksum,
			AuthorID:      e.AuthorID.String(),
			AuthorName:    e.AuthorName,
			AuthorURL:     e.AuthorAvatarURL,
			AuthorDeleted: e.AuthorDeleted,
			DeviceID:      e.DeviceID.String(),
			DeviceName:    e.DeviceName,
			CreatedAt:     e.CreatedAt.Format(time.RFC3339),
			Purged:        e.Purged,
		})
	}

	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) ListChanges(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	var sinceEventID int64
	if sinceStr := r.URL.Query().Get("since"); sinceStr != "" {
		sinceEventID, err = strconv.ParseInt(sinceStr, 10, 64)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid since query parameter")
			return
		}
	}

	var limit int
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		limit, err = strconv.Atoi(limitStr)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid limit query parameter")
			return
		}
	}

	result, err := h.files.ListChanges(r.Context(), claims.UserID, vaultID, sinceEventID, limit)
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	resp := make([]syncEventResponse, 0, len(result.Events))
	for _, e := range result.Events {
		resp = append(resp, syncEventResponse{
			ID:        e.ID,
			VaultID:   e.VaultID.String(),
			EventType: string(e.EventType),
			FilePath:  e.FilePath,
			Version:   e.Version,
			ActorID:   e.ActorID.String(),
			DeviceID:  e.DeviceID.String(),
			Metadata:  e.Metadata,
			CreatedAt: e.CreatedAt.Format(time.RFC3339),
		})
	}

	w.Header().Set("X-Has-More", strconv.FormatBool(result.HasMore))
	if result.NextCursor > 0 {
		w.Header().Set("X-Next-Cursor", strconv.FormatInt(result.NextCursor, 10))
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) BulkGetFileInfo(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	var req bulkGetFileInfoRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}

	if len(req.FilePaths) == 0 {
		httpx.WriteJSON(w, http.StatusOK, []fileInfoResponse{})
		return
	}
	if len(req.FilePaths) > maxBulkFileInfoPaths {
		httpx.WriteError(w, http.StatusBadRequest, "too many file_paths")
		return
	}

	files, err := h.files.BulkGetFileInfo(r.Context(), BulkGetFileInfoInput{
		UserID:    claims.UserID,
		VaultID:   vaultID,
		FilePaths: req.FilePaths,
	})
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	resp := make([]fileInfoResponse, 0, len(files))
	for i := range files {
		resp = append(resp, toFileInfoResponse(&files[i]))
	}

	httpx.WriteJSON(w, http.StatusOK, resp)
}
