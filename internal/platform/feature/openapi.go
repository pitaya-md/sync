package feature

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[struct{}, apidocs.Body[capabilities]](api, apidocs.Op(http.MethodGet, "/meta/v1/capabilities", "getCapabilities", "Meta", "Server features and limits", false, http.StatusOK, 429, 500, 503))
}
