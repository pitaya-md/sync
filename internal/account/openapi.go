package account

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type tokenQuery struct {
	Token string `query:"token"`
}

type avatarPath struct {
	UserID string `path:"userID"`
	File   string `path:"file"`
}

func RegisterOpenAPI(api huma.API) {
	verifyPage := apidocs.Op(http.MethodGet, "/account/v1/email/verify", "verifyEmailPage", "Pages", "Email verification page", false, http.StatusOK, 404, 410, 429, 500)
	verifyPage.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML confirmation page", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[tokenQuery, struct{}](api, verifyPage)

	confirmPage := apidocs.Op(http.MethodGet, "/account/v1/email/confirm-change", "confirmEmailChangePage", "Pages", "Email change confirmation page", false, http.StatusOK, 404, 410, 429, 500)
	confirmPage.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML confirmation page", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[tokenQuery, struct{}](api, confirmPage)

	apidocs.Document[apidocs.Body[tokenRequest], apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPost, "/account/v1/email/verify", "verifyEmail", "Account", "Confirm an email address", false, http.StatusOK, 400, 404, 410, 413, 429, 500))
	apidocs.Document[apidocs.Body[tokenRequest], apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPost, "/account/v1/email/confirm-change", "confirmEmailChange", "Account", "Confirm an email change", false, http.StatusOK, 400, 404, 409, 410, 413, 429, 500))

	forgot := apidocs.Op(http.MethodPost, "/account/v1/password/forgot", "forgotPassword", "Account", "Request a password reset email", false, http.StatusAccepted, 400, 404, 413, 429, 500)
	apidocs.Document[apidocs.Body[forgotPasswordRequest], apidocs.Body[httpx.StatusPayload]](api, forgot)

	resetPage := apidocs.Op(http.MethodGet, "/account/v1/password/reset", "resetPasswordPage", "Pages", "Password reset page", false, http.StatusOK, 404, 410, 429, 500)
	resetPage.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML reset page", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[tokenQuery, struct{}](api, resetPage)

	apidocs.Document[apidocs.Body[resetCodeRequest], apidocs.Body[resetCodeResponse]](api, apidocs.Op(http.MethodPost, "/account/v1/password/reset/code", "exchangeResetCode", "Account", "Exchange a password reset code for a reset token", false, http.StatusOK, 400, 404, 413, 429, 500))
	apidocs.Document[apidocs.Body[resetPrepareRequest], apidocs.Body[resetPrepareResponse]](api, apidocs.Op(http.MethodPost, "/account/v1/password/reset/prepare", "prepareResetPassword", "Account", "Fetch reset preview before a password reset", false, http.StatusOK, 400, 404, 413, 429, 500))

	apidocs.Document[apidocs.Body[tokenRequest], apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPost, "/account/v1/password/reset", "resetPassword", "Account", "Reset the password with a token", false, http.StatusOK, 400, 404, 410, 413, 429, 500, 503))

	apidocs.Document[struct{}, apidocs.Body[AccountResponse]](api, apidocs.Op(http.MethodGet, "/account/v1/me/", "getMe", "Account", "Get the current account", true, http.StatusOK, 400, 401, 404, 429, 500))
	apidocs.Document[apidocs.Body[updateProfileRequest], apidocs.Body[AccountResponse]](api, apidocs.Op(http.MethodPatch, "/account/v1/me/", "updateMe", "Account", "Update display name or locale", true, http.StatusOK, 400, 401, 413, 429, 500))
	apidocs.Document[apidocs.Body[changePasswordRequest], struct{}](api, apidocs.Op(http.MethodPut, "/account/v1/me/password", "changePassword", "Account", "Change the password", true, http.StatusNoContent, 400, 401, 413, 429, 500, 503))
	apidocs.Document[apidocs.Body[requestEmailChangeRequest], apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPost, "/account/v1/me/email", "requestEmailChange", "Account", "Change the email address", true, http.StatusOK, 400, 401, 409, 413, 429, 500))
	apidocs.Document[struct{}, apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPost, "/account/v1/me/email/verification", "sendEmailVerification", "Account", "Resend the verification email", true, http.StatusAccepted, 400, 401, 404, 429, 500))

	avatarPut := apidocs.Op(http.MethodPut, "/account/v1/me/avatar", "setAvatar", "Account", "Upload an avatar", true, http.StatusOK, 400, 401, 404, 413, 429, 500)
	avatarPut.RequestBody = apidocs.BinaryBody("image/jpeg", "image/png", "image/gif", "image/webp")
	apidocs.Document[struct{}, apidocs.Body[AccountResponse]](api, avatarPut)
	apidocs.Document[struct{}, struct{}](api, apidocs.Op(http.MethodDelete, "/account/v1/me/avatar", "deleteAvatar", "Account", "Remove the avatar", true, http.StatusNoContent, 400, 401, 404, 429, 500))

	apidocs.Document[struct{}, apidocs.Body[keysResponse]](api, apidocs.Op(http.MethodGet, "/account/v1/me/keys", "getAccountKeys", "Keys", "Get the account identity key material", true, http.StatusOK, 400, 401, 404, 429, 500))
	setupKeys := apidocs.Op(http.MethodPut, "/account/v1/me/keys", "setupAccountKeys", "Keys", "Set up or replace the account identity", true, http.StatusOK, 400, 401, 409, 413, 429, 500, 503)
	setupKeys.Description = "Sets the auth key, the salt and the wrapped identity. Replacing the public key deletes the caller's vault keys and emits `member_key_changed` in every vault they belong to."
	apidocs.Document[apidocs.Body[setupKeysRequest], apidocs.Body[keysResponse]](api, setupKeys)
	apidocs.Document[struct{}, apidocs.Body[wrappedIdentityResponse]](api, apidocs.Op(http.MethodGet, "/account/v1/me/recovery", "getRecoveryKey", "Keys", "Get the private key wrapped by the recovery key", true, http.StatusOK, 400, 401, 404, 429, 500))
	apidocs.Document[apidocs.Body[recoveryRequest], apidocs.Body[keysResponse]](api, apidocs.Op(http.MethodPut, "/account/v1/me/recovery", "setRecoveryKey", "Keys", "Store the recovery-wrapped private key", true, http.StatusOK, 400, 401, 409, 413, 429, 500))

	avatarGet := apidocs.Op(http.MethodGet, "/avatars/v1/{userID}/{file}", "getAvatar", "Account", "Download an avatar", false, http.StatusOK, 304, 404, 429, 500)
	avatarGet.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Avatar image", "image/jpeg", &huma.Schema{Type: "string", Format: "binary"})}
	apidocs.Document[avatarPath, struct{}](api, avatarGet)
}

func DocumentPageKeys(api huma.API, op func(method, path, id, summary string, status int, errors ...int) huma.Operation) {
	apidocs.Document[struct{}, apidocs.Body[keysResponse]](api, op(http.MethodGet, "/me/keys", "getAccountPageKeys", "Get the identity key material", http.StatusOK))
	apidocs.Document[apidocs.Body[replaceRecoveryKeyRequest], apidocs.Body[keysResponse]](api, op(http.MethodPut, "/me/recovery", "replaceAccountPageRecoveryKey", "Replace the recovery key", http.StatusOK, 400, 413, 415, 503))
}
