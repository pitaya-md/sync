package profile

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
)

type loginPath struct {
	Login string `path:"login"`
}

type avatarPath struct {
	Login string `path:"login"`
	File  string `path:"file"`
}

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[loginPath, apidocs.Body[publishedResponse]](api, apidocs.Op(http.MethodGet, "/profiles/v1/{login}", "getPublicProfile", "Profiles", "Public profile of a GitHub login", false, http.StatusOK, 404, 429, 500))
	avatar := apidocs.Op(http.MethodGet, "/profiles/v1/{login}/avatar/{file}", "getPublicProfileAvatar", "Profiles", "Picture of a public profile", false, http.StatusOK, 404, 429, 500)
	avatar.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Picture", "image/jpeg", &huma.Schema{Type: "string", Format: "binary"})}
	apidocs.Document[avatarPath, struct{}](api, avatar)
}

func DocumentPage(api huma.API, op func(method, path, id, summary string, status int, errors ...int) huma.Operation) {
	apidocs.Document[struct{}, apidocs.Body[startResponse]](api, op(http.MethodPost, "/github/start", "startAccountPageGitHub", "Get the address that connects GitHub", http.StatusOK, 404))
	apidocs.Document[apidocs.Body[connectRequest], apidocs.Body[profileResponse]](api, op(http.MethodPost, "/github", "connectAccountPageGitHub", "Connect GitHub with the code it returned", http.StatusOK, 400, 404, 413, 415, 503))
	apidocs.Document[struct{}, struct{}](api, op(http.MethodDelete, "/github", "disconnectAccountPageGitHub", "Disconnect GitHub and delete the public profile", http.StatusNoContent, 404))
	apidocs.Document[struct{}, apidocs.Body[profileResponse]](api, op(http.MethodGet, "/profile", "getAccountPagePublicProfile", "Get the public profile of the account", http.StatusOK, 404))
	apidocs.Document[apidocs.Body[saveRequest], apidocs.Body[profileResponse]](api, op(http.MethodPut, "/profile", "saveAccountPagePublicProfile", "Change the public profile", http.StatusOK, 400, 404, 413, 415))
}
