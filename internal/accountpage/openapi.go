package accountpage

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

const CookieOnly = "Only for the account page: the session is a cookie and requests from other origins are refused."

type pageInput struct {
	Lang string `query:"lang" enum:"en,pt-BR"`
}

func RegisterOpenAPI(api huma.API) {
	link := apidocs.Op(http.MethodPost, "/account/v1/page-link", "createAccountPageLink", "Account", "Create a single-use code that opens the account page", true, http.StatusCreated, 400, 401, 429, 500)
	link.Description = "Open `{server}/account#code=<code>` in the browser within `expires_in` seconds."
	apidocs.Document[struct{}, apidocs.Body[linkResponse]](api, link)

	page := apidocs.Op(http.MethodGet, "/account", "accountPage", "Pages", "Account page", false, http.StatusOK, 429, 500)
	page.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML account page, without personal data", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[pageInput, struct{}](api, page)

	signIn := apidocs.Op(http.MethodPost, "/account/web/session", "signInToAccountPage", "Account page", "Sign in to the account page", false, http.StatusOK, 400, 401, 403, 413, 415, 429, 500, 503)
	signIn.Description = CookieOnly
	apidocs.Document[apidocs.Body[signInRequest], apidocs.Body[sessionResponse]](api, signIn)
	open := apidocs.Op(http.MethodPost, "/account/web/session/link", "openAccountPageLink", "Account page", "Sign in to the account page with a code from an app", false, http.StatusOK, 400, 401, 403, 409, 413, 415, 429, 500)
	open.Description = CookieOnly + " Answers `409 other_account` with the `email` of the code when the browser is signed in to another account; send `replace_account` to go on."
	apidocs.Document[apidocs.Body[openLinkRequest], apidocs.Body[sessionResponse]](api, open)
	current := apidocs.Op(http.MethodGet, "/account/web/session", "getAccountPageSession", "Account page", "Get the session of the account page", false, http.StatusOK, 401, 403, 429, 500)
	current.Description = CookieOnly
	apidocs.Document[struct{}, apidocs.Body[sessionResponse]](api, current)
	signOut := apidocs.Op(http.MethodDelete, "/account/web/session", "signOutOfAccountPage", "Account page", "Sign out of the account page", false, http.StatusNoContent, 403, 429, 500)
	signOut.Description = CookieOnly
	apidocs.Document[struct{}, struct{}](api, signOut)
}

func DocumentSessions(api huma.API, op func(method, path, id, summary string, status int, errors ...int) huma.Operation) {
	type sessionPath struct {
		SessionID string `path:"sessionID" format:"uuid"`
	}
	apidocs.Document[struct{}, apidocs.Body[[]openSessionResponse]](api, op(http.MethodGet, "/sessions", "listAccountPageSessions", "List the browsers that are signed in", http.StatusOK))
	apidocs.Document[sessionPath, struct{}](api, op(http.MethodDelete, "/sessions/{sessionID}", "endAccountPageSession", "Sign out a browser", http.StatusNoContent, 400, 404))
}
