package agent

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "AgentCreateRequest", agentCreateRequest{})
	apidocstest.AssertMatches(t, spec, "AgentUpdateRequest", agentUpdateRequest{})
	apidocstest.AssertMatches(t, spec, "AgentAccessResponse", agentAccessResponse{})
	apidocstest.AssertMatches(t, spec, "AgentChangesResponse", agentChangesResponse{})
	apidocstest.AssertMatches(t, spec, "AgentChangeResponse", agentChangeResponse{})
	apidocstest.AssertMatches(t, spec, "AgentRunResponse", agentRunResponse{})
	apidocstest.AssertMatches(t, spec, "AgentTokenRequest", agentTokenRequest{})
	apidocstest.AssertMatches(t, spec, "AgentTokenResponse", agentTokenResponse{})
}
