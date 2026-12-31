package subscription

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "CreateCheckoutRequest", createCheckoutRequest{})
	apidocstest.AssertMatches(t, spec, "CreateCheckoutResponse", createCheckoutResponse{})
	apidocstest.AssertMatches(t, spec, "StatusResponse", StatusResponse{})
	apidocstest.AssertMatches(t, spec, "UsageResponse", UsageResponse{})
}
