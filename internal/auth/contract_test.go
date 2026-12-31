package auth

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "PreloginRequest", preloginRequest{})
	apidocstest.AssertMatches(t, spec, "PreloginResponse", preloginResponse{})
	apidocstest.AssertMatches(t, spec, "RegisterRequest", registerRequest{})
	apidocstest.AssertMatches(t, spec, "RegisterResponse", registerResponse{})
	apidocstest.AssertMatches(t, spec, "RegistrationCodeRequest", registrationCodeRequest{})
	apidocstest.AssertMatches(t, spec, "RegistrationCodeResponse", registrationCodeResponse{})
	apidocstest.AssertMatches(t, spec, "LoginRequest", loginRequest{})
	apidocstest.AssertMatches(t, spec, "LoginResponse", loginResponse{})
	apidocstest.AssertMatches(t, spec, "AuthorizeRequest", authorizeRequest{})
	apidocstest.AssertMatches(t, spec, "AuthorizeResponse", authorizeResponse{})
	apidocstest.AssertMatches(t, spec, "ExchangeRequest", exchangeRequest{})
	apidocstest.AssertMatches(t, spec, "IdentityRequest", identityRequest{})
	apidocstest.AssertMatches(t, spec, "IdentityResponse", identityResponse{})
	apidocstest.AssertMatches(t, spec, "RefreshRequest", refreshRequest{})
	apidocstest.AssertMatches(t, spec, "RefreshResponse", refreshResponse{})
	apidocstest.AssertMatches(t, spec, "LogoutRequest", logoutRequest{})
}
