package deletion

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

func DocumentPage(api huma.API, op func(method, path, id, summary string, status int, errors ...int) huma.Operation) {
	apidocs.Document[struct{}, apidocs.Body[previewResponse]](api, op(http.MethodGet, "/me/deletion", "previewAccountDeletion", "See what goes with the account, and what needs a new owner first", http.StatusOK, 404))
	apidocs.Document[apidocs.Body[deleteRequest], struct{}](api, op(http.MethodPost, "/me/deletion", "deleteAccount", "Delete the account; every shared vault and team needs a decision", http.StatusNoContent, 400, 413, 415, 503))
}
