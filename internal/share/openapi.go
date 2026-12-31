package share

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

type vaultPath struct {
	VaultID string `path:"vaultID"`
}

type sharePath struct {
	VaultID string `path:"vaultID"`
	ShareID string `path:"shareID"`
}

type publicSharePath struct {
	ShareID string `path:"shareID"`
}

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[vaultPath, apidocs.Body[[]shareResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/shares/", "listShares", "Shares", "List shared notes", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))
	type createInput struct {
		VaultID string `path:"vaultID"`
		Body    createShareRequest
	}
	apidocs.Document[createInput, apidocs.Body[shareResponse]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/shares/", "createShare", "Shares", "Create a public link for a note", true, http.StatusCreated, 400, 401, 402, 403, 404, 413, 429, 500))
	type updateInput struct {
		VaultID string `path:"vaultID"`
		ShareID string `path:"shareID"`
		Body    updateShareRequest
	}
	apidocs.Document[updateInput, apidocs.Body[shareResponse]](api, apidocs.Op(http.MethodPatch, "/sync/v1/vaults/{vaultID}/shares/{shareID}", "updateShare", "Shares", "Change a share's expiry", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500))
	apidocs.Document[sharePath, struct{}](api, apidocs.Op(http.MethodDelete, "/sync/v1/vaults/{vaultID}/shares/{shareID}", "revokeShare", "Shares", "Revoke a public link", true, http.StatusNoContent, 400, 401, 402, 403, 404, 429, 500))

	publish := apidocs.Op(http.MethodPut, "/sync/v1/vaults/{vaultID}/shares/{shareID}/content", "publishShareContent", "Shares", "Upload the encrypted share bundle", true, http.StatusOK, 400, 401, 402, 403, 404, 411, 413, 429, 500, 503, 507)
	publish.RequestBody = apidocs.BinaryBody("application/octet-stream")
	apidocs.Document[sharePath, apidocs.Body[shareResponse]](api, publish)

	page := apidocs.Op(http.MethodGet, "/s/{shareID}", "sharePage", "Pages", "Shared note viewer page", false, http.StatusOK, 404, 429, 500)
	page.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML viewer", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[publicSharePath, struct{}](api, page)

	content := apidocs.Op(http.MethodGet, "/share/v1/{shareID}", "getShareContent", "Shares", "Download a shared note's ciphertext", false, http.StatusOK, 304, 404, 429, 500)
	content.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Encrypted bundle", "application/octet-stream", &huma.Schema{Type: "string", Format: "binary"})}
	apidocs.Document[publicSharePath, struct{}](api, content)
}
