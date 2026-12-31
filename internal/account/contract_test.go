package account

import (
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI, func(api huma.API) {
		DocumentPageKeys(api, func(method, path, id, summary string, status int, errors ...int) huma.Operation {
			return apidocs.Op(method, path, id, "Account page", summary, false, status, errors...)
		})
	})
	apidocstest.AssertMatches(t, spec, "AccountResponse", AccountResponse{})
	apidocstest.AssertMatches(t, spec, "UpdateProfileRequest", updateProfileRequest{})
	apidocstest.AssertMatches(t, spec, "ChangePasswordRequest", changePasswordRequest{})
	apidocstest.AssertMatches(t, spec, "RequestEmailChangeRequest", requestEmailChangeRequest{})
	apidocstest.AssertMatches(t, spec, "ForgotPasswordRequest", forgotPasswordRequest{})
	apidocstest.AssertMatches(t, spec, "TokenRequest", tokenRequest{})
	apidocstest.AssertMatches(t, spec, "ResetCodeRequest", resetCodeRequest{})
	apidocstest.AssertMatches(t, spec, "ResetCodeResponse", resetCodeResponse{})
	apidocstest.AssertMatches(t, spec, "ResetPrepareRequest", resetPrepareRequest{})
	apidocstest.AssertMatches(t, spec, "ResetPrepareResponse", resetPrepareResponse{})
	apidocstest.AssertMatches(t, spec, "KeysResponse", keysResponse{})
	apidocstest.AssertMatches(t, spec, "WrappedIdentityResponse", wrappedIdentityResponse{})
	apidocstest.AssertMatches(t, spec, "SetupKeysRequest", setupKeysRequest{})
	apidocstest.AssertMatches(t, spec, "RecoveryRequest", recoveryRequest{})
	apidocstest.AssertMatches(t, spec, "ReplaceRecoveryKeyRequest", replaceRecoveryKeyRequest{})
}
