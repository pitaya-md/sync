package share

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "ShareResponse", shareResponse{})
	apidocstest.AssertMatches(t, spec, "CreateShareRequest", createShareRequest{})
	apidocstest.AssertMatches(t, spec, "UpdateShareRequest", updateShareRequest{})
}
