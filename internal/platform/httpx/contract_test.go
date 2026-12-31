package httpx

import (
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(func(api huma.API) {
		apidocs.Document[struct{}, struct{}](api, apidocs.Op(http.MethodGet, "/health", "errorSchema", "Health", "Error schema", false, http.StatusOK, http.StatusBadRequest))
	})
	apidocstest.AssertMatches(t, spec, "ErrorResponse", ErrorResponse{})
}
