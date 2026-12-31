package server

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
	"github.com/pitaya-md/sync/internal/subscription"
)

func TestOpenAPIContract(t *testing.T) {
	spec := GenerateOpenAPI()
	apidocstest.AssertMatches(t, spec, "VaultCursorResponse", vaultCursorResponse{})
	apidocstest.AssertMatches(t, spec, "OverviewDevice", overviewDevice{})
	apidocstest.AssertMatches(t, spec, "AccountOverviewResponse", accountOverviewResponse{})
	apidocstest.AssertMatches(t, spec, "MemberDevice", memberDevice{})
	apidocstest.AssertMatches(t, spec, "PresencePeer", presencePeer{})
	apidocstest.AssertMatches(t, spec, "VaultOverviewResponse", vaultOverviewResponse{})
	apidocstest.AssertMatches(t, spec, "BillingResponse", subscription.BillingResponse{})
	apidocstest.AssertMatches(t, spec, "PortalRequest", subscription.PortalRequest{})
	apidocstest.AssertMatches(t, spec, "PortalResponse", subscription.PortalResponse{})
}
