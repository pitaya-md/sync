package device

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

type devicePath struct {
	DeviceID string `path:"deviceID"`
}

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[struct{}, apidocs.Body[[]DeviceResponse]](api, apidocs.Op(http.MethodGet, "/devices/v1/", "listDevices", "Devices", "List the account's devices", true, http.StatusOK, 400, 401, 429, 500))
	apidocs.Document[devicePath, apidocs.Body[DeviceResponse]](api, apidocs.Op(http.MethodGet, "/devices/v1/{deviceID}", "getDevice", "Devices", "Get a device", true, http.StatusOK, 400, 401, 404, 429, 500))
	apidocs.Document[devicePath, struct{}](api, apidocs.Op(http.MethodDelete, "/devices/v1/{deviceID}", "revokeDevice", "Devices", "Revoke a device", true, http.StatusNoContent, 400, 401, 403, 404, 429, 500))
	type updateInput struct {
		DeviceID string `path:"deviceID"`
		Body     updateDeviceRequest
	}
	apidocs.Document[updateInput, apidocs.Body[DeviceResponse]](api, apidocs.Op(http.MethodPatch, "/devices/v1/{deviceID}", "updateDevice", "Devices", "Rename a device", true, http.StatusOK, 400, 401, 404, 413, 429, 500))
}
