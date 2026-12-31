package server

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/account"
	"github.com/pitaya-md/sync/internal/accountpage"
	"github.com/pitaya-md/sync/internal/agent"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/auth"
	"github.com/pitaya-md/sync/internal/deletion"
	"github.com/pitaya-md/sync/internal/device"
	"github.com/pitaya-md/sync/internal/file"
	"github.com/pitaya-md/sync/internal/platform/feature"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/profile"
	"github.com/pitaya-md/sync/internal/realtime"
	"github.com/pitaya-md/sync/internal/share"
	"github.com/pitaya-md/sync/internal/subscription"
	"github.com/pitaya-md/sync/internal/team"
	"github.com/pitaya-md/sync/internal/template"
	"github.com/pitaya-md/sync/internal/vault"
)

type vaultPath struct {
	VaultID string `path:"vaultID"`
}

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[struct{}, apidocs.Body[HealthResponse]](api, apidocs.Op(http.MethodGet, "/health", "getHealth", "Health", "Liveness probe", false, http.StatusOK, 429, 500))
	ready := apidocs.Op(http.MethodGet, "/ready", "getReadiness", "Health", "Readiness probe", false, http.StatusOK, 429, 500, 503)
	apidocs.Document[struct{}, apidocs.Body[HealthResponse]](api, ready)
	apidocs.Document[struct{}, apidocs.Body[accountOverviewResponse]](api, apidocs.Op(http.MethodGet, "/account/v1/overview", "getAccountOverview", "Account", "Everything a client needs after login", true, http.StatusOK, 400, 401, 429, 500))
	apidocs.Document[vaultPath, apidocs.Body[vaultOverviewResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/overview", "getVaultOverview", "Vaults", "Everything a vault settings screen needs", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
}

func registerAccountPage(api huma.API) {
	const tag = "Account page"
	op := func(method, path, id, summary string, status int, errors ...int) huma.Operation {
		operation := apidocs.Op(method, "/account/web"+path, id, tag, summary, false, status, append(errors, 401, 403, 409, 429, 500)...)
		operation.Description = accountpage.CookieOnly + " `X-Account-ID` names the account that the page shows; a change without it, or any request with another account than that of the session, is `409 other_account`."
		return operation
	}
	withBody := func(operation huma.Operation, body *huma.RequestBody) huma.Operation {
		operation.RequestBody = body
		return operation
	}
	type devicePath struct {
		DeviceID string `path:"deviceID" format:"uuid"`
	}
	apidocs.Document[struct{}, apidocs.Body[account.AccountResponse]](api, op(http.MethodGet, "/me", "getAccountPageProfile", "Get the account", http.StatusOK))
	apidocs.Document[struct{}, apidocs.Body[account.AccountResponse]](api, withBody(op(http.MethodPatch, "/me", "updateAccountPageProfile", "Update display name or locale", http.StatusOK, 400, 413, 415), apidocs.JSONBody("UpdateProfileRequest")))
	apidocs.Document[struct{}, apidocs.Body[httpx.StatusPayload]](api, withBody(op(http.MethodPost, "/me/email", "changeAccountPageEmail", "Change the email address", http.StatusOK, 400, 413, 415, 503), apidocs.JSONBody("RequestEmailChangeRequest")))
	apidocs.Document[struct{}, apidocs.Body[httpx.StatusPayload]](api, op(http.MethodPost, "/me/email/verification", "sendAccountPageVerification", "Resend the verification email", http.StatusAccepted, 404))
	apidocs.Document[struct{}, struct{}](api, withBody(op(http.MethodPut, "/me/password", "changeAccountPagePassword", "Change the password; the page and the device that opened it stay signed in", http.StatusNoContent, 400, 413, 415, 503), apidocs.JSONBody("ChangePasswordRequest")))
	account.DocumentPageKeys(api, op)
	apidocs.Document[struct{}, apidocs.Body[account.AccountResponse]](api, withBody(op(http.MethodPut, "/me/avatar", "setAccountPageAvatar", "Upload an avatar", http.StatusOK, 400, 404, 413, 415), apidocs.BinaryBody("image/jpeg", "image/png", "image/gif", "image/webp")))
	apidocs.Document[struct{}, struct{}](api, op(http.MethodDelete, "/me/avatar", "deleteAccountPageAvatar", "Remove the avatar", http.StatusNoContent, 404))
	accountpage.DocumentSessions(api, op)
	profile.DocumentPage(api, op)
	deletion.DocumentPage(api, op)
	apidocs.Document[struct{}, apidocs.Body[[]device.DeviceResponse]](api, op(http.MethodGet, "/devices", "listAccountPageDevices", "List the devices", http.StatusOK))
	apidocs.Document[devicePath, apidocs.Body[device.DeviceResponse]](api, withBody(op(http.MethodPatch, "/devices/{deviceID}", "renameAccountPageDevice", "Rename a device", http.StatusOK, 400, 404, 413, 415), apidocs.JSONBody("UpdateDeviceRequest")))
	apidocs.Document[devicePath, struct{}](api, op(http.MethodDelete, "/devices/{deviceID}", "removeAccountPageDevice", "Sign out a device", http.StatusNoContent, 400, 404))
	apidocs.Document[struct{}, apidocs.Body[subscription.UsageResponse]](api, op(http.MethodGet, "/usage", "getAccountPageUsage", "Get plan and usage", http.StatusOK, 404))
	apidocs.Document[struct{}, apidocs.Body[subscription.BillingResponse]](api, op(http.MethodGet, "/billing", "getAccountPageBilling", "Get the paid plan as Stripe knows it", http.StatusOK, 404))
	apidocs.Document[struct{}, apidocs.Body[subscription.BillingResponse]](api, op(http.MethodPost, "/billing/refresh", "refreshAccountPageBilling", "Read the paid plan from Stripe and store it", http.StatusOK, 404))
	apidocs.Document[struct{}, apidocs.Body[subscription.CreateCheckoutResponse]](api, withBody(op(http.MethodPost, "/billing/checkout", "createAccountPageCheckout", "Open the payment page of Stripe", http.StatusOK, 400, 404, 413, 415), apidocs.JSONBody("CreateCheckoutRequest")))
	apidocs.Document[apidocs.Body[subscription.PortalRequest], apidocs.Body[subscription.PortalResponse]](api, op(http.MethodPost, "/billing/portal", "openAccountPagePortal", "Open the billing pages of Stripe: card, invoices or cancel", http.StatusOK, 400, 402, 404, 413, 415))
}

func GenerateOpenAPI() []byte {
	return apidocs.Generate(
		RegisterOpenAPI,
		auth.RegisterOpenAPI,
		accountpage.RegisterOpenAPI,
		account.RegisterOpenAPI,
		device.RegisterOpenAPI,
		vault.RegisterOpenAPI,
		team.RegisterOpenAPI,
		file.RegisterOpenAPI,
		share.RegisterOpenAPI,
		template.RegisterOpenAPI,
		realtime.RegisterOpenAPI,
		subscription.RegisterOpenAPI,
		profile.RegisterOpenAPI,
		registerAccountPage,
		agent.RegisterOpenAPI,
		feature.RegisterOpenAPI,
	)
}
