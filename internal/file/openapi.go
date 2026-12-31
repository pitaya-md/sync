package file

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type vaultPath struct {
	VaultID string `path:"vaultID"`
}

type filePathQuery struct {
	VaultID string `path:"vaultID"`
	Path    string `query:"path"`
}

type downloadQuery struct {
	VaultID string `path:"vaultID"`
	Path    string `query:"path"`
	Version int    `query:"version"`
}

type listQuery struct {
	VaultID        string `path:"vaultID"`
	IncludeDeleted bool   `query:"include_deleted"`
	Limit          int    `query:"limit"`
	Cursor         string `query:"cursor"`
}

type changesQuery struct {
	VaultID string `path:"vaultID"`
	Since   int64  `query:"since"`
	Limit   int    `query:"limit"`
}

type deltasQuery struct {
	VaultID      string `path:"vaultID"`
	Path         string `query:"path"`
	SinceVersion int    `query:"since_version"`
	Limit        int    `query:"limit"`
}

func RegisterOpenAPI(api huma.API) {
	upload := apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/files", "uploadSnapshot", "Files", "Upload an encrypted file snapshot", true, http.StatusCreated, 400, 401, 402, 403, 404, 409, 411, 413, 429, 500, 503, 507)
	upload.RequestBody = apidocs.BinaryBody("application/octet-stream")
	apidocs.Document[vaultPath, apidocs.Body[fileInfoResponse]](api, upload)

	download := apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/files", "downloadSnapshot", "Files", "Download an encrypted file snapshot", true, http.StatusOK, 304, 400, 401, 402, 403, 404, 429, 500)
	download.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Encrypted snapshot", "application/octet-stream", &huma.Schema{Type: "string", Format: "binary"})}
	apidocs.Document[downloadQuery, struct{}](api, download)

	apidocs.Document[filePathQuery, struct{}](api, apidocs.Op(http.MethodDelete, "/sync/v1/vaults/{vaultID}/files", "deleteFile", "Files", "Delete a file", true, http.StatusNoContent, 400, 401, 402, 403, 404, 409, 429, 500))

	batch := apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/files/batch", "batchDownload", "Files", "Download many snapshots in one stream", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500, 503)
	batch.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Batch stream", BatchContentType, &huma.Schema{Type: "string", Format: "binary"})}
	batch.Extensions = map[string]any{"x-frame-header": map[string]any{"$ref": "#/components/schemas/BatchFrameHeader"}}
	apidocs.Document[struct {
		VaultID string `path:"vaultID"`
		Body    batchRequest
	}, struct{}](api, batch)

	type bulkInput struct {
		VaultID string `path:"vaultID"`
		Body    bulkGetFileInfoRequest
	}
	apidocs.Document[bulkInput, apidocs.Body[[]fileInfoResponse]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/files/bulk", "bulkGetFileInfo", "Files", "Fetch metadata for many files", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500))

	type deltaInput struct {
		VaultID string `path:"vaultID"`
		Body    uploadDeltaRequest
	}
	apidocs.Document[deltaInput, apidocs.Body[fileInfoResponse]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/files/deltas", "uploadDelta", "Files", "Upload an encrypted delta", true, http.StatusCreated, 400, 401, 402, 403, 404, 409, 413, 429, 500, 507))
	apidocs.Document[deltasQuery, apidocs.Body[[]deltaResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/files/deltas", "downloadDeltas", "Files", "List deltas since a version", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))
	apidocs.Document[filePathQuery, apidocs.Body[[]historyEntryResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/files/history", "getFileHistory", "Files", "List recent snapshots of a file", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))
	apidocs.Document[vaultPath, apidocs.Body[historyUsageResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/history/usage", "getHistoryUsage", "Files", "Measure what a history cleanup would free", true, http.StatusOK, 400, 401, 402, 403, 429, 500))
	type purgeHistoryInput struct {
		VaultID string `path:"vaultID"`
		Body    purgeHistoryRequest
	}
	apidocs.Document[purgeHistoryInput, apidocs.Body[purgeHistoryResponse]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/history/purge", "purgeHistory", "Files", "Delete the content of old versions and deleted files for good", true, http.StatusOK, 400, 401, 402, 403, 413, 429, 500))
	apidocs.Document[filePathQuery, apidocs.Body[fileInfoResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/files/info", "getFileInfo", "Files", "Get file metadata", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))
	apidocs.Document[listQuery, apidocs.Body[[]fileInfoResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/files/list", "listFiles", "Files", "List current files", true, http.StatusOK, 304, 400, 401, 402, 403, 404, 429, 500))

	type renameInput struct {
		VaultID string `path:"vaultID"`
		Body    renameFileRequest
	}
	apidocs.Document[renameInput, apidocs.Body[fileInfoResponse]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/files/rename", "renameFile", "Files", "Rename a file", true, http.StatusOK, 400, 401, 402, 403, 404, 409, 413, 429, 500))
	apidocs.Document[filePathQuery, apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/files/restore", "restoreFile", "Files", "Undelete a file", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))

	apidocs.Document[vaultPath, apidocs.Body[vaultStateResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/state", "getVaultState", "Files", "Probe vault sync state", true, http.StatusOK, 400, 401, 402, 403, 429, 500))
	apidocs.Document[changesQuery, apidocs.Body[[]syncEventResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/changes", "listChanges", "Changes", "Poll sync events since a cursor", true, http.StatusOK, 400, 401, 402, 403, 404, 410, 429, 500))
	type cursorInput struct {
		VaultID string `path:"vaultID"`
		Body    updateCursorRequest
	}
	apidocs.Document[cursorInput, struct{}](api, apidocs.Op(http.MethodPut, "/sync/v1/vaults/{vaultID}/cursor", "updateCursor", "Changes", "Store this device's sync position", true, http.StatusNoContent, 400, 401, 402, 403, 404, 413, 429, 500))

	apidocs.AddSchema(api, batchFrameHeader{}, "BatchFrameHeader")
}
