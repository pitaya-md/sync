package file

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

func (h *Handler) DeleteFile(w http.ResponseWriter, r *http.Request) {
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

	filePath := r.URL.Query().Get("path")
	if filePath == "" {
		httpx.WriteError(w, http.StatusBadRequest, "missing path query parameter")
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

	err = h.files.DeleteFile(r.Context(), DeleteFileInput{
		UserID:      claims.UserID,
		DeviceID:    deviceID,
		VaultID:     vaultID,
		FilePath:    filePath,
		BaseVersion: baseVersion,
	})
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) RestoreFile(w http.ResponseWriter, r *http.Request) {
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

	filePath := r.URL.Query().Get("path")
	if filePath == "" {
		httpx.WriteError(w, http.StatusBadRequest, "missing path query parameter")
		return
	}

	err = h.files.RestoreFile(r.Context(), RestoreFileInput{
		UserID:   claims.UserID,
		DeviceID: deviceID,
		VaultID:  vaultID,
		FilePath: filePath,
	})
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) RenameFile(w http.ResponseWriter, r *http.Request) {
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

	var req renameFileRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}

	info, err := h.files.RenameFile(r.Context(), RenameFileInput{
		UserID:   claims.UserID,
		DeviceID: deviceID,
		VaultID:  vaultID,
		OldPath:  req.OldPath,
		NewPath:  req.NewPath,

		BaseVersion: req.BaseVersion,
	})
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, toFileInfoResponse(info))
}
