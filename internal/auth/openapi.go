package auth

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[apidocs.Body[preloginRequest], apidocs.Body[preloginResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/prelogin", "prelogin", "Auth", "Get KDF parameters for an email", false, http.StatusOK, 400, 413, 429, 500))
	apidocs.Document[apidocs.Body[registerRequest], apidocs.Body[registerResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/register", "register", "Auth", "Create an account", false, http.StatusCreated, 400, 403, 409, 413, 429, 500, 503))
	apidocs.Document[apidocs.Body[registrationCodeRequest], apidocs.Body[registrationCodeResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/register/code", "sendRegistrationCode", "Auth", "Email a code that confirms the address of a new account", false, http.StatusAccepted, 400, 403, 404, 413, 429, 500, 503))
	apidocs.Document[apidocs.Body[loginRequest], apidocs.Body[loginResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/login", "login", "Auth", "Log in and register the device", false, http.StatusOK, 400, 401, 403, 409, 413, 429, 500, 503))
	apidocs.Document[apidocs.Body[authorizeRequest], apidocs.Body[authorizeResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/authorize", "authorize", "Auth", "Create a single-use sign-in code for an app", false, http.StatusOK, 400, 401, 413, 429, 500, 503))
	apidocs.Document[apidocs.Body[exchangeRequest], apidocs.Body[loginResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/token", "exchangeCode", "Auth", "Exchange a sign-in code and register the device", false, http.StatusOK, 400, 403, 409, 413, 429, 500))
	apidocs.Document[apidocs.Body[identityRequest], apidocs.Body[identityResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/identity", "identify", "Auth", "Exchange a code of an allowed website for the identity of the person", false, http.StatusOK, 400, 404, 413, 429, 500))
	apidocs.Document[apidocs.Body[refreshRequest], apidocs.Body[refreshResponse]](api, apidocs.Op(http.MethodPost, "/auth/v1/token/refresh", "refreshToken", "Auth", "Rotate the refresh token", false, http.StatusOK, 400, 401, 403, 413, 429, 500))
	apidocs.Document[apidocs.Body[logoutRequest], apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPost, "/auth/v1/logout", "logout", "Auth", "Log out this device or every device", true, http.StatusOK, 400, 401, 429, 500))

	type signInPageInput struct {
		RedirectURI         string `query:"redirect_uri" required:"true"`
		CodeChallenge       string `query:"code_challenge" required:"true"`
		CodeChallengeMethod string `query:"code_challenge_method" required:"true" enum:"S256"`
		State               string `query:"state" required:"true" minLength:"16" maxLength:"128"`
		DeviceName          string `query:"device_name" maxLength:"64"`
		Mode                string `query:"mode" enum:"sign_in,register"`
		Lang                string `query:"lang" enum:"en,pt-BR"`
	}
	signInPage := apidocs.Op(http.MethodGet, "/sign-in", "signInPage", "Pages", "Sign-in page for an app", false, http.StatusOK, 400, 429, 500)
	signInPage.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML sign-in page", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[signInPageInput, struct{}](api, signInPage)
}
