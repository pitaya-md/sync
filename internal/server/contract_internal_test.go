package server

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := GenerateOpenAPI()
	apidocstest.AssertMatches(t, spec, "VaultCursorResponse", vaultCursorResponse{})
	apidocstest.AssertMatches(t, spec, "OverviewDevice", overviewDevice{})
	apidocstest.AssertMatches(t, spec, "AccountOverviewResponse", accountOverviewResponse{})
	apidocstest.AssertMatches(t, spec, "MemberDevice", memberDevice{})
	apidocstest.AssertMatches(t, spec, "PresencePeer", presencePeer{})
	apidocstest.AssertMatches(t, spec, "VaultOverviewResponse", vaultOverviewResponse{})
}
