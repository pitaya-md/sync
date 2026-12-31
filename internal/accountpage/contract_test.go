package accountpage

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "LinkResponse", linkResponse{})
	apidocstest.AssertMatches(t, spec, "SignInRequest", signInRequest{})
	apidocstest.AssertMatches(t, spec, "OpenLinkRequest", openLinkRequest{})
	apidocstest.AssertMatches(t, spec, "SessionResponse", sessionResponse{})
}
