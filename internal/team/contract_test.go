package team

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "CreateTeamRequest", createTeamRequest{})
	apidocstest.AssertMatches(t, spec, "UpdateTeamRequest", updateTeamRequest{})
	apidocstest.AssertMatches(t, spec, "TeamResponse", TeamResponse{})
	apidocstest.AssertMatches(t, spec, "TeamMemberResponse", TeamMemberResponse{})
	apidocstest.AssertMatches(t, spec, "UpdateTeamMemberRequest", updateTeamMemberRequest{})
	apidocstest.AssertMatches(t, spec, "CreateTeamInviteRequest", createTeamInviteRequest{})
	apidocstest.AssertMatches(t, spec, "TeamInviteResponse", TeamInviteResponse{})
	apidocstest.AssertMatches(t, spec, "TeamInviteVaultRequest", teamInviteVaultRequest{})
	apidocstest.AssertMatches(t, spec, "TeamInviteVaultResponse", TeamInviteVaultResponse{})
	apidocstest.AssertMatches(t, spec, "TeamInviteReferenceRequest", teamInviteReferenceRequest{})
	apidocstest.AssertMatches(t, spec, "TeamInvitePreviewResponse", teamInvitePreviewResponse{})
	apidocstest.AssertMatches(t, spec, "AddTeamVaultMemberRequest", addTeamVaultMemberRequest{})
	apidocstest.AssertMatches(t, spec, "UpdateTeamVaultMemberRequest", updateTeamVaultMemberRequest{})
	apidocstest.AssertMatches(t, spec, "TeamVaultMemberResponse", TeamVaultMemberResponse{})
	apidocstest.AssertMatches(t, spec, "TeamVaultResponse", TeamVaultResponse{})
}
