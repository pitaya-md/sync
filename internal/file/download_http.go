package file

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
)

func (h *Handler) DownloadSnapshot(w http.ResponseWriter, r *http.Request) {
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

	var version int
	if versionStr := r.URL.Query().Get("version"); versionStr != "" {
		version, err = strconv.Atoi(versionStr)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid version query parameter")
			return
		}
	}

	result, err := h.files.DownloadSnapshot(r.Context(), claims.UserID, vaultID, filePath, version)
	if err != nil {
		handleFileError(w, r, "download", err)
		return
	}
	telemetry.SyncOperation(r.Context(), "download", "ok", result.Snapshot.SizeBytes)
	defer result.Reader.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-File-Path", result.Snapshot.FilePath)
	w.Header().Set("X-File-Path-Encoded", url.PathEscape(result.Snapshot.FilePath))
	w.Header().Set("X-File-Version", strconv.Itoa(result.FileVersion))
	w.Header().Set("X-Snapshot-Version", strconv.Itoa(result.Snapshot.Version))
	w.Header().Set("X-Checksum", result.Snapshot.Checksum)
	w.Header().Set("X-Size-Bytes", strconv.FormatInt(result.Snapshot.SizeBytes, 10))
	w.Header().Set("X-Created-By", result.Snapshot.CreatedBy.String())
	w.Header().Set("X-Device-ID", result.Snapshot.DeviceID.String())
	w.Header().Set("X-Author-Device-ID", result.Snapshot.DeviceID.String())
	w.Header().Set("X-Snapshot-ID", result.Snapshot.ID.String())
	etag := `"` + result.Snapshot.ID.String() + `"`
	w.Header().Set("ETag", etag)
	if version > 0 {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, result.Reader)
}

func (h *Handler) DownloadDeltas(w http.ResponseWriter, r *http.Request) {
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

	var sinceVersion int
	if sinceStr := r.URL.Query().Get("since_version"); sinceStr != "" {
		sinceVersion, err = strconv.Atoi(sinceStr)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid since_version query parameter")
			return
		}
	}

	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 0 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid limit query parameter")
			return
		}
	}

	result, err := h.files.DownloadDeltas(r.Context(), claims.UserID, vaultID, filePath, sinceVersion, limit)
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	resp := make([]deltaResponse, 0, len(result.Deltas))
	for _, d := range result.Deltas {
		resp = append(resp, deltaResponse{
			ID:             d.ID.String(),
			FilePath:       d.FilePath,
			BaseVersion:    d.BaseVersion,
			TargetVersion:  d.TargetVersion,
			EncryptedDelta: base64.StdEncoding.EncodeToString(d.EncryptedDelta),
			SizeBytes:      d.SizeBytes,
			CreatedBy:      d.CreatedBy.String(),
			DeviceID:       d.DeviceID.String(),
			CreatedAt:      d.CreatedAt.Format(time.RFC3339),
		})
	}

	if result.NextCursor != "" {
		w.Header().Set("X-Next-Cursor", result.NextCursor)
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}
