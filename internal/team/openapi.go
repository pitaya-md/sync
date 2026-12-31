package team

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type teamPath struct {
	TeamID string `path:"teamID"`
}

type teamUserPath struct {
	TeamID string `path:"teamID"`
	UserID string `path:"userID"`
}

type teamInvitePath struct {
	TeamID   string `path:"teamID"`
	InviteID string `path:"inviteID"`
}

type teamVaultPath struct {
	TeamID  string `path:"teamID"`
	VaultID string `path:"vaultID"`
}

func RegisterOpenAPI(api huma.API) {
	apidocs.Document[struct{}, apidocs.Body[[]TeamResponse]](api, apidocs.Op(http.MethodGet, "/teams/v1/", "listTeams", "Teams", "List teams the caller belongs to", true, http.StatusOK, 401, 429, 500))
	apidocs.Document[apidocs.Body[createTeamRequest], apidocs.Body[TeamResponse]](api, apidocs.Op(http.MethodPost, "/teams/v1/", "createTeam", "Teams", "Create a team", true, http.StatusCreated, 400, 401, 413, 429, 500))
	apidocs.Document[teamPath, apidocs.Body[TeamResponse]](api, apidocs.Op(http.MethodGet, "/teams/v1/{teamID}/", "getTeam", "Teams", "Get a team", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type updateTeamInput struct {
		TeamID string `path:"teamID"`
		Body   updateTeamRequest
	}
	apidocs.Document[updateTeamInput, apidocs.Body[TeamResponse]](api, apidocs.Op(http.MethodPatch, "/teams/v1/{teamID}/", "updateTeam", "Teams", "Rename a team", true, http.StatusOK, 400, 401, 403, 404, 413, 429, 500))
	apidocs.Document[teamPath, struct{}](api, apidocs.Op(http.MethodDelete, "/teams/v1/{teamID}/", "deleteTeam", "Teams", "Delete a team", true, http.StatusNoContent, 400, 401, 403, 404, 429, 500))
	imagePut := apidocs.Op(http.MethodPut, "/teams/v1/{teamID}/image", "setTeamImage", "Teams", "Upload a team image", true, http.StatusOK, 400, 401, 403, 404, 413, 429, 500, 507)
	imagePut.RequestBody = apidocs.BinaryBody("image/jpeg", "image/png", "image/gif", "image/webp")
	apidocs.Document[teamPath, apidocs.Body[TeamResponse]](api, imagePut)
	apidocs.Document[teamPath, struct{}](api, apidocs.Op(http.MethodDelete, "/teams/v1/{teamID}/image", "deleteTeamImage", "Teams", "Remove the team image", true, http.StatusNoContent, 400, 401, 403, 404, 429, 500))
	type teamImagePath struct {
		TeamID string `path:"teamID"`
		File   string `path:"file"`
	}
	imageGet := apidocs.Op(http.MethodGet, "/team-images/v1/{teamID}/{file}", "getTeamImage", "Teams", "Download a team image", false, http.StatusOK, 304, 404, 429, 500)
	imageGet.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Team image", "image/jpeg", &huma.Schema{Type: "string", Format: "binary"})}
	apidocs.Document[teamImagePath, struct{}](api, imageGet)

	apidocs.Document[teamPath, apidocs.Body[[]TeamMemberResponse]](api, apidocs.Op(http.MethodGet, "/teams/v1/{teamID}/members/", "listTeamMembers", "Teams", "List team members", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type updateMemberInput struct {
		TeamID string `path:"teamID"`
		UserID string `path:"userID"`
		Body   updateTeamMemberRequest
	}
	apidocs.Document[updateMemberInput, apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPatch, "/teams/v1/{teamID}/members/{userID}", "updateTeamMember", "Teams", "Change a team member role", true, http.StatusOK, 400, 401, 403, 404, 413, 429, 500))
	apidocs.Document[teamUserPath, struct{}](api, apidocs.Op(http.MethodDelete, "/teams/v1/{teamID}/members/{userID}", "removeTeamMember", "Teams", "Remove a team member or leave the team", true, http.StatusNoContent, 400, 401, 403, 404, 429, 500))

	type listVaultsInput struct {
		TeamID  string `path:"teamID"`
		Include string `query:"include" enum:"members" doc:"Owner and admins only: adds the members of each vault"`
	}
	apidocs.Document[listVaultsInput, apidocs.Body[[]TeamVaultResponse]](api, apidocs.Op(http.MethodGet, "/teams/v1/{teamID}/vaults/", "listTeamVaults", "Teams", "List team vaults visible to the caller", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type addVaultMemberInput struct {
		TeamID  string `path:"teamID"`
		VaultID string `path:"vaultID"`
		Body    addTeamVaultMemberRequest
	}
	apidocs.Document[addVaultMemberInput, struct{}](api, apidocs.Op(http.MethodPost, "/teams/v1/{teamID}/vaults/{vaultID}/members", "addTeamVaultMember", "Teams", "Add a team member to a team vault", true, http.StatusNoContent, 400, 401, 403, 404, 409, 413, 429, 500))

	type teamVaultMemberPath struct {
		TeamID  string `path:"teamID"`
		VaultID string `path:"vaultID"`
		UserID  string `path:"userID"`
	}
	type updateVaultMemberInput struct {
		TeamID  string `path:"teamID"`
		VaultID string `path:"vaultID"`
		UserID  string `path:"userID"`
		Body    updateTeamVaultMemberRequest
	}
	apidocs.Document[updateVaultMemberInput, apidocs.Body[httpx.StatusPayload]](api, apidocs.Op(http.MethodPatch, "/teams/v1/{teamID}/vaults/{vaultID}/members/{userID}", "updateTeamVaultMember", "Teams", "Change a role in a team vault", true, http.StatusOK, 400, 401, 403, 404, 413, 429, 500))
	apidocs.Document[teamVaultMemberPath, struct{}](api, apidocs.Op(http.MethodDelete, "/teams/v1/{teamID}/vaults/{vaultID}/members/{userID}", "removeTeamVaultMember", "Teams", "Remove someone from a team vault", true, http.StatusNoContent, 400, 401, 403, 404, 429, 500))

	apidocs.Document[struct{}, apidocs.Body[[]TeamInviteResponse]](api, apidocs.Op(http.MethodGet, "/teams/v1/invites", "listMyTeamInvites", "Teams", "List pending team invites for the caller", true, http.StatusOK, 401, 429, 500))
	apidocs.Document[apidocs.Body[teamInviteReferenceRequest], apidocs.Body[TeamResponse]](api, apidocs.Op(http.MethodPost, "/teams/v1/invites/accept", "acceptTeamInvite", "Teams", "Accept a team invite", true, http.StatusOK, 400, 401, 403, 404, 409, 410, 413, 429, 500))
	apidocs.Document[apidocs.Body[teamInviteReferenceRequest], struct{}](api, apidocs.Op(http.MethodPost, "/teams/v1/invites/decline", "declineTeamInvite", "Teams", "Decline a team invite", true, http.StatusNoContent, 400, 401, 403, 404, 409, 410, 413, 429, 500))
	type inviteTokenPath struct {
		Token string `path:"token"`
	}
	apidocs.Document[inviteTokenPath, apidocs.Body[teamInvitePreviewResponse]](api, apidocs.Op(http.MethodGet, "/team-invites/v1/{token}", "previewTeamInvite", "Teams", "Preview a team invite by token", false, http.StatusOK, 404, 409, 410, 429, 500))
	invitePage := apidocs.Op(http.MethodGet, "/team-invite/{token}", "teamInvitePage", "Pages", "Team invite landing page", false, http.StatusOK, 404, 410, 429, 500)
	invitePage.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Page that opens the app or declines the invite", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[inviteTokenPath, struct{}](api, invitePage)
	declinePage := apidocs.Op(http.MethodPost, "/team-invite/{token}/decline", "declineTeamInvitePage", "Pages", "Decline a team invite (form post)", false, http.StatusOK, 404, 410, 429, 500)
	declinePage.Responses = map[string]*huma.Response{"200": apidocs.ContentResponse("Invite declined", "text/html", &huma.Schema{Type: "string"})}
	apidocs.Document[inviteTokenPath, struct{}](api, declinePage)
	apidocs.Document[teamPath, apidocs.Body[[]TeamInviteResponse]](api, apidocs.Op(http.MethodGet, "/teams/v1/{teamID}/invites/", "listTeamInvites", "Teams", "List pending invites of a team", true, http.StatusOK, 400, 401, 403, 404, 429, 500))
	type createInviteInput struct {
		TeamID string `path:"teamID"`
		Body   createTeamInviteRequest
	}
	apidocs.Document[createInviteInput, apidocs.Body[TeamInviteResponse]](api, apidocs.Op(http.MethodPost, "/teams/v1/{teamID}/invites/", "createTeamInvite", "Teams", "Invite someone to a team", true, http.StatusCreated, 400, 401, 403, 404, 409, 413, 429, 500))
	apidocs.Document[teamInvitePath, struct{}](api, apidocs.Op(http.MethodDelete, "/teams/v1/{teamID}/invites/{inviteID}", "deleteTeamInvite", "Teams", "Delete a team invite", true, http.StatusNoContent, 400, 401, 403, 404, 429, 500))
}
