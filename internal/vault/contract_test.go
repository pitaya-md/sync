package vault

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "GroupResponse", GroupResponse{})
	apidocstest.AssertMatches(t, spec, "AccessEntryPayload", AccessEntryPayload{})
	apidocstest.AssertMatches(t, spec, "AccessRuleResponse", AccessRuleResponse{})
	apidocstest.AssertMatches(t, spec, "EffectiveAccessResponse", EffectiveAccessResponse{})
	apidocstest.AssertMatches(t, spec, "CreateGroupRequest", createGroupRequest{})
	apidocstest.AssertMatches(t, spec, "UpdateGroupRequest", updateGroupRequest{})
	apidocstest.AssertMatches(t, spec, "GrantPayload", GrantPayload{})
	apidocstest.AssertMatches(t, spec, "CreateInviteRequest", createInviteRequest{})
	apidocstest.AssertMatches(t, spec, "InviteResponse", InviteResponse{})
	apidocstest.AssertMatches(t, spec, "AcceptInviteRequest", acceptInviteRequest{})
	apidocstest.AssertMatches(t, spec, "AcceptInviteResponse", acceptInviteResponse{})
	apidocstest.AssertMatches(t, spec, "InvitePreviewResponse", invitePreviewResponse{})
	apidocstest.AssertMatches(t, spec, "MemberResponse", MemberResponse{})
	apidocstest.AssertMatches(t, spec, "UpdateMemberRoleRequest", updateMemberRoleRequest{})
	apidocstest.AssertMatches(t, spec, "CreateVaultRequest", createVaultRequest{})
	apidocstest.AssertMatches(t, spec, "VaultResponse", VaultResponse{})
	apidocstest.AssertMatches(t, spec, "VaultSummaryResponse", VaultSummaryResponse{})
	apidocstest.AssertMatches(t, spec, "UpdateVaultRequest", updateVaultRequest{})
	apidocstest.AssertMatches(t, spec, "VaultKeyResponse", vaultKeyResponse{})
	apidocstest.AssertMatches(t, spec, "VaultKeyRequest", vaultKeyRequest{})
	apidocstest.AssertMatches(t, spec, "PendingKeyResponse", pendingKeyResponse{})
	apidocstest.AssertMatches(t, spec, "PublicKeyRequest", publicKeyRequest{})
	apidocstest.AssertMatches(t, spec, "PublicKeyResponse", publicKeyResponse{})
}
