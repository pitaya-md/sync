package file

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type historyUsagePart struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes"`
}

type historyUsageResponse struct {
	OldVersions      historyUsagePart `json:"old_versions"`
	DeletedFiles     historyUsagePart `json:"deleted_files"`
	ReclaimableBytes int64            `json:"reclaimable_bytes"`
	AsOf             string           `json:"as_of"`
}

func historyVaultID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return uuid.Nil, false
	}
	return vaultID, true
}

type purgeHistoryRequest struct {
	Before string `json:"before"`
}

type purgeHistoryResponse struct {
	FreedBytes int64 `json:"freed_bytes"`
	HasMore    bool  `json:"has_more"`
}

func (h *Handler) GetHistoryUsage(w http.ResponseWriter, r *http.Request) {
	vaultID, ok := historyVaultID(w, r)
	if !ok {
		return
	}
	usage, err := h.files.GetHistoryUsage(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, vaultID)
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, historyUsageResponse{
		OldVersions:      historyUsagePart{Count: usage.OldVersionCount, Bytes: usage.OldVersionBytes},
		DeletedFiles:     historyUsagePart{Count: usage.DeletedFileCount, Bytes: usage.DeletedFileBytes},
		ReclaimableBytes: usage.OldVersionBytes + usage.DeletedFileBytes,
		AsOf:             usage.AsOf.Format(time.RFC3339Nano),
	})
}

func (h *Handler) PurgeHistory(w http.ResponseWriter, r *http.Request) {
	vaultID, ok := historyVaultID(w, r)
	if !ok {
		return
	}
	var req purgeHistoryRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	before, err := time.Parse(time.RFC3339Nano, req.Before)
	if err != nil {
		handleFileError(w, r, "", domain.ErrInvalidInput)
		return
	}
	result, err := h.files.PurgeHistory(r.Context(), PurgeHistoryInput{
		UserID: httpx.ClaimsFromContext(r.Context()).UserID, VaultID: vaultID, Before: before,
	})
	if err != nil {
		handleFileError(w, r, "", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, purgeHistoryResponse{FreedBytes: result.FreedBytes, HasMore: result.HasMore})
}
