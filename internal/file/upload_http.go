package file

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
)

func (h *Handler) UploadSnapshot(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	deviceID := httpx.DeviceID(r.Context())

	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	filePath, err := filePathFromHeader(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid X-File-Path header")
		return
	}
	if filePath == "" {
		httpx.WriteError(w, http.StatusBadRequest, "missing X-File-Path header")
		return
	}

	var baseVersion *int
	if raw := r.Header.Get("X-Base-Version"); raw != "" {
		parsed, parseErr := strconv.Atoi(raw)
		if parseErr != nil || parsed < 0 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid X-Base-Version header")
			return
		}
		baseVersion = &parsed
	}

	checksum := r.Header.Get("X-Local-Hash")
	if checksum == "" {
		checksum = r.Header.Get("X-Checksum")
	}
	contentType := r.Header.Get("X-Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadReadTimeout))

	info, err := h.files.UploadSnapshot(r.Context(), UploadSnapshotInput{
		UserID:      claims.UserID,
		DeviceID:    deviceID,
		VaultID:     vaultID,
		FilePath:    filePath,
		Checksum:    checksum,
		ContentType: contentType,
		SizeBytes:   r.ContentLength,
		BaseVersion: baseVersion,
		Data:        r.Body,
	})
	if err != nil {
		handleFileError(w, r, "snapshot", err)
		return
	}
	telemetry.SyncOperation(r.Context(), "snapshot", "ok", r.ContentLength)

	status := http.StatusCreated
	if info.Unchanged {
		status = http.StatusOK
	}
	httpx.WriteJSON(w, status, toFileInfoResponse(info))
}

func (h *Handler) UploadDelta(w http.ResponseWriter, r *http.Request) {
	claims := httpx.ClaimsFromContext(r.Context())
	if claims == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	deviceID := httpx.DeviceID(r.Context())

	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}

	var req uploadDeltaRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}

	encryptedData, err := base64.StdEncoding.DecodeString(req.EncryptedData)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid encrypted_data: must be base64 encoded")
		return
	}

	info, err := h.files.UploadDelta(r.Context(), UploadDeltaInput{
		UserID:        claims.UserID,
		DeviceID:      deviceID,
		VaultID:       vaultID,
		FilePath:      req.FilePath,
		BaseVersion:   req.BaseVersion,
		Checksum:      req.Checksum,
		SizeBytes:     req.SizeBytes,
		EncryptedData: encryptedData,
	})
	if err != nil {
		handleFileError(w, r, "delta", err)
		return
	}
	telemetry.SyncOperation(r.Context(), "delta", "ok", int64(len(encryptedData)))

	httpx.WriteJSON(w, http.StatusCreated, toFileInfoResponse(info))
}
