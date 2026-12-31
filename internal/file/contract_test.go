package file

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "UploadDeltaRequest", uploadDeltaRequest{})
	apidocstest.AssertMatches(t, spec, "DeltaResponse", deltaResponse{})
	apidocstest.AssertMatches(t, spec, "RenameFileRequest", renameFileRequest{})
	apidocstest.AssertMatches(t, spec, "HistoryUsageResponse", historyUsageResponse{})
	apidocstest.AssertMatches(t, spec, "PurgeHistoryRequest", purgeHistoryRequest{})
	apidocstest.AssertMatches(t, spec, "PurgeHistoryResponse", purgeHistoryResponse{})
	apidocstest.AssertMatches(t, spec, "HistoryEntryResponse", historyEntryResponse{})
	apidocstest.AssertMatches(t, spec, "SyncEventResponse", syncEventResponse{})
	apidocstest.AssertMatches(t, spec, "FileInfoResponse", fileInfoResponse{})
	apidocstest.AssertMatches(t, spec, "BulkGetFileInfoRequest", bulkGetFileInfoRequest{})
	apidocstest.AssertMatches(t, spec, "BatchRequest", batchRequest{})
	apidocstest.AssertMatches(t, spec, "BatchFrameHeader", batchFrameHeader{})
	apidocstest.AssertMatches(t, spec, "UpdateCursorRequest", updateCursorRequest{})
	apidocstest.AssertMatches(t, spec, "VaultStateResponse", vaultStateResponse{})
}
