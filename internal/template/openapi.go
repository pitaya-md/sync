package template

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

type vaultPath struct {
	VaultID string `path:"vaultID"`
}

type templatePath struct {
	VaultID    string `path:"vaultID"`
	TemplateID string `path:"templateID"`
}

type slugPath struct {
	Slug string `path:"slug"`
}

type marketQuery struct {
	Kind string `query:"kind"`
	Q    string `query:"q"`
}

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[vaultPath, apidocs.Body[[]templateResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/templates/", "listTemplates", "Templates", "List templates visible to the caller", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))
	type createInput struct {
		VaultID string `path:"vaultID"`
		Body    createTemplateRequest
	}
	apidocs.Document[createInput, apidocs.Body[templateResponse]](api, apidocs.Op(http.MethodPost, "/sync/v1/vaults/{vaultID}/templates/", "createTemplate", "Templates", "Create a template", true, http.StatusCreated, 400, 401, 402, 403, 404, 413, 429, 500))
	type updateInput struct {
		VaultID    string `path:"vaultID"`
		TemplateID string `path:"templateID"`
		Body       updateTemplateRequest
	}
	apidocs.Document[updateInput, apidocs.Body[templateResponse]](api, apidocs.Op(http.MethodPatch, "/sync/v1/vaults/{vaultID}/templates/{templateID}", "updateTemplate", "Templates", "Update template metadata", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500))
	apidocs.Document[templatePath, struct{}](api, apidocs.Op(http.MethodDelete, "/sync/v1/vaults/{vaultID}/templates/{templateID}", "deleteTemplate", "Templates", "Delete a template", true, http.StatusNoContent, 400, 401, 402, 403, 404, 429, 500))
	apidocs.Document[templatePath, apidocs.Body[payloadResponse]](api, apidocs.Op(http.MethodGet, "/sync/v1/vaults/{vaultID}/templates/{templateID}/payload", "getTemplatePayload", "Templates", "Get a template payload", true, http.StatusOK, 400, 401, 402, 403, 404, 429, 500))
	type replaceInput struct {
		VaultID    string `path:"vaultID"`
		TemplateID string `path:"templateID"`
		Body       replacePayloadRequest
	}
	apidocs.Document[replaceInput, apidocs.Body[templateResponse]](api, apidocs.Op(http.MethodPut, "/sync/v1/vaults/{vaultID}/templates/{templateID}/payload", "replaceTemplatePayload", "Templates", "Replace a template payload", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500))
	apidocs.Document[marketQuery, apidocs.Body[[]publicTemplateResponse]](api, apidocs.Op(http.MethodGet, "/template/v1/market", "listMarketTemplates", "Templates", "Browse the public template marketplace", false, http.StatusOK, 400, 404, 429, 500))
	apidocs.Document[slugPath, apidocs.Body[publicPayloadResponse]](api, apidocs.Op(http.MethodGet, "/template/v1/{slug}", "getPublicTemplate", "Templates", "Get a public template by slug", false, http.StatusOK, 404, 429, 500))
}
