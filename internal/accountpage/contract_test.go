package accountpage

import (
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "LinkResponse", linkResponse{})
	apidocstest.AssertMatches(t, spec, "SignInRequest", signInRequest{})
	apidocstest.AssertMatches(t, spec, "OpenLinkRequest", openLinkRequest{})
	apidocstest.AssertMatches(t, spec, "SessionResponse", sessionResponse{})

	op := func(method, path, id, summary string, status int, errors ...int) huma.Operation {
		return apidocs.Op(method, path, id, "Account page", summary, false, status, errors...)
	}
	sessions := apidocs.Generate(func(api huma.API) { DocumentSessions(api, op) })
	apidocstest.AssertMatches(t, sessions, "OpenSessionResponse", openSessionResponse{})
}
