package device

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "DeviceResponse", DeviceResponse{})
	apidocstest.AssertMatches(t, spec, "UpdateDeviceRequest", updateDeviceRequest{})
}
