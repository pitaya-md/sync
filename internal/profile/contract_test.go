package profile

import (
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	op := func(method, path, id, summary string, status int, errors ...int) huma.Operation {
		return apidocs.Op(method, path, id, "Account page", summary, false, status, errors...)
	}
	spec := apidocs.Generate(RegisterOpenAPI, func(api huma.API) { DocumentPage(api, op) })
	apidocstest.AssertMatches(t, spec, "StartResponse", startResponse{})
	apidocstest.AssertMatches(t, spec, "ConnectRequest", connectRequest{})
	apidocstest.AssertMatches(t, spec, "SaveRequest", saveRequest{})
	apidocstest.AssertMatches(t, spec, "ProfileResponse", profileResponse{})
	apidocstest.AssertMatches(t, spec, "PublishedResponse", publishedResponse{})
}
