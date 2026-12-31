package subscription

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "CreateCheckoutRequest", CreateCheckoutRequest{})
	apidocstest.AssertMatches(t, spec, "CreateCheckoutResponse", CreateCheckoutResponse{})
	apidocstest.AssertMatches(t, spec, "StatusResponse", StatusResponse{})
	apidocstest.AssertMatches(t, spec, "UsageResponse", UsageResponse{})
}
