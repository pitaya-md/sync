package file

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/rs/zerolog/log"
)

type Handler struct {
	files *Service
}

const (
	maxBulkFileInfoPaths = 1000
	uploadReadTimeout    = 10 * time.Minute
	filePathEncodingURI  = "uri"
)

func filePathFromHeader(r *http.Request) (string, error) {
	filePath := r.Header.Get("X-File-Path")
	if r.Header.Get("X-File-Path-Encoding") != filePathEncodingURI {
		return filePath, nil
	}
	return url.PathUnescape(filePath)
}

func NewHandler(files *Service) *Handler {
	return &Handler{files: files}
}

type uploadDeltaRequest struct {
	FilePath      string `json:"file_path"`
	BaseVersion   int    `json:"base_version"`
	Checksum      string `json:"checksum"`
	SizeBytes     int64  `json:"size_bytes"`
	EncryptedData string `json:"encrypted_data"`
}

type deltaResponse struct {
	ID             string `json:"id"`
	FilePath       string `json:"file_path"`
	BaseVersion    int    `json:"base_version"`
	TargetVersion  int    `json:"target_version"`
	EncryptedDelta string `json:"encrypted_delta"`
	SizeBytes      int64  `json:"size_bytes"`
	CreatedBy      string `json:"created_by"`
	DeviceID       string `json:"device_id"`
	CreatedAt      string `json:"created_at"`
}

type renameFileRequest struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`

	BaseVersion *int `json:"base_version,omitempty"`
}

type historyEntryResponse struct {
	SnapshotID    string `json:"snapshot_id"`
	Version       int    `json:"version"`
	SizeBytes     int64  `json:"size_bytes"`
	Checksum      string `json:"checksum"`
	AuthorID      string `json:"author_id"`
	AuthorName    string `json:"author_name"`
	AuthorURL     string `json:"author_avatar_url,omitempty"`
	AuthorDeleted bool   `json:"author_deleted,omitempty"`
	DeviceID      string `json:"device_id"`
	DeviceName    string `json:"device_name"`
	CreatedAt     string `json:"created_at"`
	Purged        bool   `json:"purged,omitempty"`
}

type syncEventResponse struct {
	ID        int64          `json:"id"`
	VaultID   string         `json:"vault_id"`
	EventType string         `json:"event_type"`
	FilePath  string         `json:"file_path"`
	Version   int            `json:"version"`
	ActorID   string         `json:"actor_id"`
	DeviceID  string         `json:"device_id"`
	Metadata  map[string]any `json:"metadata"`
	CreatedAt string         `json:"created_at"`
}

type fileInfoResponse struct {
	VaultID        string `json:"vault_id"`
	FilePath       string `json:"file_path"`
	Version        int    `json:"version"`
	SnapshotID     string `json:"snapshot_id,omitempty"`
	Checksum       string `json:"checksum"`
	SizeBytes      int64  `json:"size_bytes"`
	ContentType    string `json:"content_type"`
	Deleted        bool   `json:"deleted"`
	NeedsSnapshot  bool   `json:"needs_snapshot,omitempty"`
	LastModifiedBy string `json:"last_modified_by"`
	LastDeviceID   string `json:"last_device_id"`
	CreatedBy      string `json:"created_by,omitempty"`
	UpdatedAt      string `json:"updated_at"`
	CreatedAt      string `json:"created_at"`
	Purged         bool   `json:"purged,omitempty"`
}

func toFileInfoResponse(info *FileInfo) fileInfoResponse {
	resp := fileInfoResponse{
		VaultID:        info.VaultID.String(),
		FilePath:       info.FilePath,
		Version:        info.Version,
		Checksum:       info.Checksum,
		SizeBytes:      info.SizeBytes,
		ContentType:    info.ContentType,
		Deleted:        info.Deleted,
		NeedsSnapshot:  info.NeedsSnapshot,
		LastModifiedBy: info.LastModifiedBy.String(),
		LastDeviceID:   info.LastDeviceID.String(),
		UpdatedAt:      info.UpdatedAt.Format(time.RFC3339),
		CreatedAt:      info.CreatedAt.Format(time.RFC3339),
		Purged:         info.Purged,
	}
	if info.SnapshotID != uuid.Nil {
		resp.SnapshotID = info.SnapshotID.String()
	}
	if info.CreatedBy != uuid.Nil {
		resp.CreatedBy = info.CreatedBy.String()
	}
	return resp
}

type bulkGetFileInfoRequest struct {
	FilePaths []string `json:"file_paths"`
}

type vaultStateResponse struct {
	VaultID       string `json:"vault_id"`
	LatestEventID int64  `json:"latest_event_id"`
	FileCount     int    `json:"file_count"`
	StateHash     string `json:"state_hash"`
}

func handleFileError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	if operation != "" {
		telemetry.SyncOperation(r.Context(), operation, fileResult(err), 0)
	}
	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		httpx.WriteErrorWithCode(w, http.StatusRequestEntityTooLarge, "request body too large", "file_too_large")
		return
	}

	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, domain.ErrInvalidInput.Error(), "invalid_input")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteErrorWithCode(w, http.StatusNotFound, "not found", "not_found")
	case errors.Is(err, domain.ErrVaultAccessDenied):
		httpx.WriteErrorWithCode(w, http.StatusForbidden, "vault access denied", "vault_access_denied")
	case errors.Is(err, domain.ErrInsufficientRole):
		httpx.WriteErrorWithCode(w, http.StatusForbidden, "insufficient permissions", "insufficient_role")
	case errors.Is(err, domain.ErrConflict):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "version conflict", "conflict")
	case errors.Is(err, domain.ErrAlreadyExists):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "already exists", "path_exists")
	case errors.Is(err, domain.ErrFileTooLarge):
		httpx.WriteErrorWithCode(w, http.StatusRequestEntityTooLarge, "file too large", "file_too_large")
	case errors.Is(err, domain.ErrDeltaTooLarge):
		httpx.WriteErrorWithCode(w, http.StatusRequestEntityTooLarge, "delta too large, upload a snapshot instead", "delta_too_large")
	case errors.Is(err, domain.ErrQuotaExceeded):
		telemetry.LimitRejection(r.Context(), "quota_exceeded")
		telemetry.AttachTrace(r.Context(), log.Warn()).Msg("storage quota exceeded")
		httpx.WriteErrorWithCode(w, http.StatusInsufficientStorage, "storage quota exceeded", "quota_exceeded")
	case errors.Is(err, domain.ErrCursorExpired):
		httpx.WriteErrorWithCode(w, http.StatusGone, "cursor is older than the retained history, run a full resync", "cursor_expired")
	default:
		if httpx.WriteDomainError(w, err) {
			return
		}
		telemetry.AttachTrace(r.Context(), log.Error()).Err(err).Msg("file request failed")
		httpx.WriteInternalError(w)
	}
}

func fileResult(err error) string {
	switch {
	case errors.Is(err, domain.ErrQuotaExceeded):
		return "quota_exceeded"
	case errors.Is(err, domain.ErrConflict):
		return "conflict"
	case errors.Is(err, domain.ErrNotFound):
		return "not_found"
	case errors.Is(err, domain.ErrDeltaTooLarge), errors.Is(err, domain.ErrFileTooLarge):
		return "too_large"
	default:
		return "error"
	}
}
