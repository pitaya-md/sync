package vault

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type vaultPath struct {
	VaultID string `path:"vaultID"`
}

type userPath struct {
	UserID string `path:"userID"`
}

type vaultUserPath struct {
	VaultID string `path:"vaultID"`
	UserID  string `path:"userID"`
}

type vaultGroupPath struct {
	VaultID string `path:"vaultID"`
	GroupID string `path:"groupID"`
}

type vaultInvitePath struct {
	VaultID  string `path:"vaultID"`
	InviteID string `path:"inviteID"`
}

type tokenPath struct {
	Token string `path:"token"`
}

func RegisterOpenAPI(api huma.API) {
	type listVaultsInput struct {
		Include string `query:"include" enum:"summary" doc:"Adds a summary of the files the caller can read in each vault"`
	}
	apidocs.Document[listVaultsInput, apidocs.Body[[]VaultResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/", "listVaults", "Vaults", "List vaults the caller is a member of", true, http.StatusOK, 400, 401, 429, 500))
	apidocs.Document[apidocs.Body[createVaultRequest], apidocs.Body[VaultResponse]](api, apidocs.Op(http.MethodPost, "/vaults/v1/", "createVault", "Vaults", "Create a vault", true, http.StatusCreated, 400, 401, 402, 403, 409, 413, 429, 500))
	getVault := apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/", "getVault", "Vaults", "Get a vault", true, http.StatusOK, 400, 401, 403, 404, 429, 500)
	getVault.Extensions = map[string]any{"x-effective-access": map[string]any{"$ref": "#/components/schemas/EffectiveAccessResponse"}}
	apidocs.Document[vaultPath, apidocs.Body[VaultResponse]](api, getVault)
	type updateVaultInput struct {
		VaultID string `path:"vaultID"`
		Body    updateVaultRequest
	}
	apidocs.Document[updateVaultInput, apidocs.Body[VaultResponse]](api, apidocs.Op(http.MethodPatch, "/vaults/v1/{vaultID}/", "updateVault", "Vaults", "Update vault settings", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500))
	apidocs.Document[vaultPath, struct{}](api, apidocs.Op(http.MethodDelete, "/vaults/v1/{vaultID}/", "deleteVault", "Vaults", "Delete a vault", true, http.StatusNoContent, 400, 401, 402, 403, 404, 429, 500))

	apidocs.Document[vaultPath, apidocs.Body[[]MemberResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/members/", "listMembers", "Members", "List vault members", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type updateMemberInput struct {
		VaultID string `path:"vaultID"`
		UserID  string `path:"userID"`
		Body    updateMemberRoleRequest
	}
	apidocs.Document[updateMemberInput, apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPatch, "/vaults/v1/{vaultID}/members/{userID}", "updateMemberRole", "Members", "Change a member's role", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500))
	apidocs.Document[vaultUserPath, struct{}](api, apidocs.Op(http.MethodDelete, "/vaults/v1/{vaultID}/members/{userID}", "removeMember", "Members", "Remove a member (or leave)", true, http.StatusNoContent, 400, 401, 402, 403, 404, 429, 500))

	apidocs.Document[vaultPath, apidocs.Body[[]GroupResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/groups/", "listGroups", "Access", "List groups", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type createGroupInput struct {
		VaultID string `path:"vaultID"`
		Body    createGroupRequest
	}
	apidocs.Document[createGroupInput, apidocs.Body[GroupResponse]](api, apidocs.Op(http.MethodPost, "/vaults/v1/{vaultID}/groups/", "createGroup", "Access", "Create a group", true, http.StatusCreated, 400, 401, 402, 403, 404, 409, 413, 429, 500))
	type updateGroupInput struct {
		VaultID string `path:"vaultID"`
		GroupID string `path:"groupID"`
		Body    updateGroupRequest
	}
	apidocs.Document[updateGroupInput, apidocs.Body[GroupResponse]](api, apidocs.Op(http.MethodPatch, "/vaults/v1/{vaultID}/groups/{groupID}", "updateGroup", "Access", "Rename a group or replace its members", true, http.StatusOK, 400, 401, 402, 403, 404, 409, 413, 429, 500))
	apidocs.Document[vaultGroupPath, struct{}](api, apidocs.Op(http.MethodDelete, "/vaults/v1/{vaultID}/groups/{groupID}", "deleteGroup", "Access", "Delete a group", true, http.StatusNoContent, 400, 401, 402, 403, 404, 429, 500))

	apidocs.Document[vaultPath, apidocs.Body[[]AccessRuleResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/access/", "listAccessRules", "Access", "List path access rules", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type putRuleInput struct {
		VaultID string `path:"vaultID"`
		Body    putRuleRequest
	}
	apidocs.Document[putRuleInput, apidocs.Body[AccessRuleResponse]](api, apidocs.Op(http.MethodPut, "/vaults/v1/{vaultID}/access/", "putAccessRule", "Access", "Upsert a path access rule", true, http.StatusOK, 400, 401, 402, 403, 404, 413, 429, 500))

	apidocs.Document[struct{}, apidocs.Body[[]InviteResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/invites", "listMyInvites", "Invites", "List pending invites for the caller's email", true, http.StatusOK, 400, 401, 429, 500))
	apidocs.Document[apidocs.Body[acceptInviteRequest], apidocs.Body[acceptInviteResponse]](api, apidocs.Op(http.MethodPost, "/vaults/v1/invites/accept", "acceptInvite", "Invites", "Accept an invite", true, http.StatusOK, 400, 401, 402, 403, 404, 409, 410, 413, 429, 500))
	apidocs.Document[vaultPath, apidocs.Body[[]InviteResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/invites/", "listVaultInvites", "Invites", "List pending invites of a vault", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type createInviteInput struct {
		VaultID string `path:"vaultID"`
		Body    createInviteRequest
	}
	apidocs.Document[createInviteInput, apidocs.Body[InviteResponse]](api, apidocs.Op(http.MethodPost, "/vaults/v1/{vaultID}/invites/", "createInvite", "Invites", "Create an invite", true, http.StatusCreated, 400, 401, 402, 403, 404, 409, 413, 429, 500))
	apidocs.Document[vaultInvitePath, struct{}](api, apidocs.Op(http.MethodDelete, "/vaults/v1/{vaultID}/invites/{inviteID}", "deleteInvite", "Invites", "Delete an invite", true, http.StatusNoContent, 400, 401, 402, 403, 404, 429, 500))
	apidocs.Document[tokenPath, apidocs.Body[invitePreviewResponse]](api, apidocs.Op(http.MethodGet, "/invites/v1/{token}", "previewInvite", "Invites", "Preview an invite by token", false, http.StatusOK, 404, 409, 410, 429, 500))

	invitePage := apidocs.Op(http.MethodGet, "/invite/{token}", "invitePage", "Pages", "Invite landing page", false, http.StatusOK, 404, 410, 429, 500)
	invitePage.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML invite page", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[tokenPath, struct{}](api, invitePage)
	decline := apidocs.Op(http.MethodPost, "/invite/{token}/decline", "declineInvitePage", "Pages", "Decline an invite (form post)", false, http.StatusOK, 404, 410, 429, 500)
	decline.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("HTML decline page", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[tokenPath, struct{}](api, decline)

	apidocs.Document[apidocs.Body[publicKeyRequest], struct{}](api, apidocs.Op(http.MethodPut, "/account/v1/me/public-key", "setPublicKey", "Keys", "Set the public key (legacy accounts)", true, http.StatusNoContent, 400, 401, 409, 413, 429, 500))
	apidocs.Document[userPath, apidocs.Body[publicKeyResponse]](api, apidocs.Op(http.MethodGet, "/users/v1/{userID}/public-key", "getUserPublicKey", "Keys", "Get a user's public key", true, http.StatusOK, 400, 401, 404, 429, 500))

	type putMyKeyInput struct {
		VaultID string `path:"vaultID"`
		Body    vaultKeyRequest
	}
	type grantKeyInput struct {
		VaultID string `path:"vaultID"`
		UserID  string `path:"userID"`
		Body    vaultKeyRequest
	}
	getMyKey := apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/keys/me", "getMyVaultKey", "Keys", "Get the caller's vault key", true, http.StatusOK, 400, 401, 403, 404, 429, 500)
	getMyKey.Description = "On an e2e vault this is the caller's sealed key. On a managed vault encrypted_key is the raw vault key, returned to an authenticated member over HTTPS."
	apidocs.Document[vaultPath, apidocs.Body[vaultKeyResponse]](api, getMyKey)
	apidocs.Document[putMyKeyInput, apidocs.Body[vaultKeyResponse]](api, apidocs.Op(http.MethodPut, "/vaults/v1/{vaultID}/keys/me", "putMyVaultKey", "Keys", "Store the caller's wrapped vault key", true, http.StatusOK, 400, 401, 403, 404, 413, 429, 500))
	apidocs.Document[vaultPath, apidocs.Body[[]pendingKeyResponse]](api, apidocs.Op(http.MethodGet, "/vaults/v1/{vaultID}/keys/pending", "listPendingVaultKeys", "Keys", "List members without a vault key", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	grantKey := apidocs.Op(http.MethodPut, "/vaults/v1/{vaultID}/keys/{userID}", "grantVaultKey", "Keys", "Grant a wrapped vault key to a member", true, http.StatusOK, 400, 401, 403, 404, 409, 413, 429, 500)
	grantKey.Description = "Admin or owner. The key is sealed to the member's public key on the client and is opaque to the server. Fails with `409 key_exists` when the member already has a key, unless the caller outranks the member."
	apidocs.Document[grantKeyInput, apidocs.Body[vaultKeyResponse]](api, grantKey)

	apidocs.AddSchema(api, EffectiveAccessResponse{}, "EffectiveAccessResponse")
}
