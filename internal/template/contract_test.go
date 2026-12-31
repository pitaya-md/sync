package template

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "TemplateResponse", templateResponse{})
	apidocstest.AssertMatches(t, spec, "PublicTemplateResponse", publicTemplateResponse{})
	apidocstest.AssertMatches(t, spec, "CreateTemplateRequest", createTemplateRequest{})
	apidocstest.AssertMatches(t, spec, "PayloadResponse", payloadResponse{})
	apidocstest.AssertMatches(t, spec, "ReplacePayloadRequest", replacePayloadRequest{})
	apidocstest.AssertMatches(t, spec, "UpdateTemplateRequest", updateTemplateRequest{})
	apidocstest.AssertMatches(t, spec, "PublicPayloadResponse", publicPayloadResponse{})
}
