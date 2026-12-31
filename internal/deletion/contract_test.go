package deletion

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
	spec := apidocs.Generate(func(api huma.API) { DocumentPage(api, op) })
	apidocstest.AssertMatches(t, spec, "PreviewResponse", previewResponse{})
	apidocstest.AssertMatches(t, spec, "SharedResponse", sharedResponse{})
	apidocstest.AssertMatches(t, spec, "PersonResponse", personResponse{})
	apidocstest.AssertMatches(t, spec, "DeleteRequest", deleteRequest{})
	apidocstest.AssertMatches(t, spec, "DecisionRequest", decisionRequest{})
}
