package team

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/rs/zerolog/log"
)

type Handler struct {
	teams     *Service
	publicURL string
}

func NewHandler(teams *Service, publicURL string) *Handler {
	return &Handler{teams: teams, publicURL: publicURL}
}

type createTeamRequest struct {
	Name string `json:"name"`
}

type updateTeamRequest struct {
	Name string `json:"name"`
}

type TeamResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OwnerID   string `json:"owner_id"`
	ImageURL  string `json:"image_url,omitempty"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type TeamMemberResponse struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	Role        string `json:"role"`
	CreatedAt   string `json:"created_at"`
}

type updateTeamMemberRequest struct {
	Role string `json:"role"`
}

type teamInviteVaultRequest struct {
	VaultID string `json:"vault_id"`
	Role    string `json:"role"`
}

type TeamInviteVaultResponse struct {
	VaultID        string `json:"vault_id"`
	Name           string `json:"name"`
	Role           string `json:"role"`
	EncryptionMode string `json:"encryption_mode"`
}

type createTeamInviteRequest struct {
	ID           string                   `json:"id"`
	InviteeEmail string                   `json:"invitee_email"`
	Role         string                   `json:"role"`
	Vaults       []teamInviteVaultRequest `json:"vaults,omitempty"`
}

type TeamInviteResponse struct {
	ID           string                    `json:"id"`
	TeamID       string                    `json:"team_id"`
	TeamName     string                    `json:"team_name"`
	InviterID    string                    `json:"inviter_id"`
	InviterName  string                    `json:"inviter_name,omitempty"`
	InviteeEmail string                    `json:"invitee_email"`
	Role         string                    `json:"role"`
	InviteToken  string                    `json:"invite_token,omitempty"`
	InviteURL    string                    `json:"invite_url,omitempty"`
	ExpiresAt    string                    `json:"expires_at"`
	CreatedAt    string                    `json:"created_at"`
	Vaults       []TeamInviteVaultResponse `json:"vaults"`
}

type teamInviteReferenceRequest struct {
	Token    string `json:"token"`
	InviteID string `json:"invite_id"`
}

type addTeamVaultMemberRequest struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

type TeamVaultResponse struct {
	ID               string                    `json:"id"`
	Name             string                    `json:"name"`
	OwnerID          string                    `json:"owner_id"`
	EncryptionMode   string                    `json:"encryption_mode"`
	Role             string                    `json:"role,omitempty"`
	MemberCount      int                       `json:"member_count"`
	HasKey           bool                      `json:"has_key"`
	StorageUsedBytes int64                     `json:"storage_used_bytes"`
	Members          []TeamVaultMemberResponse `json:"members,omitempty"`
}

type TeamVaultMemberResponse struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	Role        string `json:"role"`
	HasKey      bool   `json:"has_key"`
	JoinedAt    string `json:"joined_at"`
}

type updateTeamVaultMemberRequest struct {
	Role string `json:"role"`
}

func toTeamResponse(info *Info) TeamResponse {
	return TeamResponse{
		ID: info.ID.String(), Name: info.Name, OwnerID: info.OwnerID.String(), ImageURL: info.ImageURL, Role: string(info.Role),
		CreatedAt: info.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: info.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toInviteResponse(info *InviteInfo) TeamInviteResponse {
	vaults := make([]TeamInviteVaultResponse, len(info.Vaults))
	for i, v := range info.Vaults {
		vaults[i] = TeamInviteVaultResponse{VaultID: v.VaultID.String(), Name: v.Name, Role: string(v.Role), EncryptionMode: string(v.EncryptionMode)}
	}
	return TeamInviteResponse{
		ID: info.ID.String(), TeamID: info.TeamID.String(), TeamName: info.TeamName, InviterID: info.InviterID.String(),
		InviterName: info.InviterName, InviteeEmail: info.InviteeEmail, Role: string(info.Role),
		InviteToken: info.Token, InviteURL: info.URL,
		ExpiresAt: info.ExpiresAt.UTC().Format(time.RFC3339), CreatedAt: info.CreatedAt.UTC().Format(time.RFC3339),
		Vaults: vaults,
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createTeamRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	info, err := h.teams.Create(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, req.Name)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toTeamResponse(info))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.teams.List(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	resp := make([]TeamResponse, 0, len(items))
	for i := range items {
		resp = append(resp, toTeamResponse(&items[i]))
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	info, err := h.teams.Get(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toTeamResponse(info))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	var req updateTeamRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	info, err := h.teams.Update(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID, req.Name)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toTeamResponse(info))
}

func (h *Handler) SetImage(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	info, err := h.teams.SetImage(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID, r.Body)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toTeamResponse(info))
}

func (h *Handler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	if err := h.teams.DeleteImage(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID); err != nil {
		writeTeamError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ServeImage(w http.ResponseWriter, r *http.Request) {
	teamID, err := uuid.Parse(chi.URLParam(r, "teamID"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	file := chi.URLParam(r, "file")
	if match := r.Header.Get("If-None-Match"); match != "" && match == imageETag(file) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	reader, err := h.teams.OpenImage(r.Context(), teamID, file)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	defer reader.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", imageETag(file))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

func imageETag(file string) string {
	return `"` + strings.TrimSuffix(file, ".jpg") + `"`
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	if err := h.teams.Delete(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID); err != nil {
		writeTeamError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	members, err := h.teams.ListMembers(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	resp := make([]TeamMemberResponse, 0, len(members))
	for _, m := range members {
		resp = append(resp, TeamMemberResponse{
			UserID: m.UserID.String(), Email: m.Email, DisplayName: m.DisplayName, AvatarURL: m.AvatarURL,
			Role: string(m.Role), CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) UpdateMember(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	var req updateTeamMemberRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.teams.UpdateMemberRole(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID, userID, domain.TeamRole(req.Role)); err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.StatusPayload{Status: "updated"})
}

func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	if err := h.teams.RemoveMember(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID, userID); err != nil {
		writeTeamError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListVaults(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	vaults, err := h.teams.ListVaults(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID, r.URL.Query().Get("include") == "members")
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	resp := make([]TeamVaultResponse, 0, len(vaults))
	for _, v := range vaults {
		item := TeamVaultResponse{
			ID: v.ID.String(), Name: v.Name, OwnerID: v.OwnerID.String(), EncryptionMode: string(v.EncryptionMode), Role: string(v.Role),
			MemberCount: v.MemberCount, HasKey: v.HasKey, StorageUsedBytes: v.StorageUsedBytes,
		}
		for _, m := range v.Members {
			item.Members = append(item.Members, TeamVaultMemberResponse{
				UserID: m.UserID.String(), Email: m.Email, DisplayName: m.DisplayName, AvatarURL: m.AvatarURL,
				Role: string(m.Role), HasKey: m.HasKey, JoinedAt: m.JoinedAt.UTC().Format(time.RFC3339),
			})
		}
		resp = append(resp, item)
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) AddVaultMember(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return
	}
	var req addTeamVaultMemberRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	userID, err := uuid.Parse(req.UserID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	if err := h.teams.AddVaultMember(r.Context(), AddVaultMemberInput{
		ActorID: httpx.ClaimsFromContext(r.Context()).UserID, TeamID: teamID, VaultID: vaultID, UserID: userID, Role: domain.VaultRole(req.Role),
	}); err != nil {
		writeTeamError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) UpdateVaultMember(w http.ResponseWriter, r *http.Request) {
	ref, ok := vaultMemberRef(w, r)
	if !ok {
		return
	}
	var req updateTeamVaultMemberRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.teams.UpdateVaultMemberRole(r.Context(), ref, domain.VaultRole(req.Role)); err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.StatusPayload{Status: "updated"})
}

func (h *Handler) RemoveVaultMember(w http.ResponseWriter, r *http.Request) {
	ref, ok := vaultMemberRef(w, r)
	if !ok {
		return
	}
	if err := h.teams.RemoveVaultMember(r.Context(), ref); err != nil {
		writeTeamError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func vaultMemberRef(w http.ResponseWriter, r *http.Request) (VaultMemberRef, bool) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return VaultMemberRef{}, false
	}
	vaultID, err := uuid.Parse(chi.URLParam(r, "vaultID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
		return VaultMemberRef{}, false
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user id")
		return VaultMemberRef{}, false
	}
	return VaultMemberRef{ActorID: httpx.ClaimsFromContext(r.Context()).UserID, TeamID: teamID, VaultID: vaultID, UserID: userID}, true
}

func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	var req createTeamInviteRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	var id uuid.UUID
	if req.ID != "" {
		parsed, err := uuid.Parse(req.ID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		id = parsed
	}
	vaults := make([]InviteVaultInput, len(req.Vaults))
	for i, item := range req.Vaults {
		vaultID, err := uuid.Parse(item.VaultID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid vault id")
			return
		}
		vaults[i] = InviteVaultInput{VaultID: vaultID, Role: domain.VaultRole(item.Role)}
	}
	info, err := h.teams.CreateInvite(r.Context(), CreateInviteInput{
		ID: id, ActorID: httpx.ClaimsFromContext(r.Context()).UserID, TeamID: teamID, InviteeEmail: req.InviteeEmail, Role: domain.TeamRole(req.Role), Vaults: vaults,
	})
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toInviteResponse(info))
}

func (h *Handler) ListInvites(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	invites, err := h.teams.ListInvites(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	resp := make([]TeamInviteResponse, 0, len(invites))
	for i := range invites {
		resp = append(resp, toInviteResponse(&invites[i]))
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) DeleteInvite(w http.ResponseWriter, r *http.Request) {
	teamID, ok := teamIDParam(w, r)
	if !ok {
		return
	}
	inviteID, err := uuid.Parse(chi.URLParam(r, "inviteID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid invite id")
		return
	}
	if err := h.teams.DeleteInvite(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID, teamID, inviteID); err != nil {
		writeTeamError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListMyInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := h.teams.ListMyInvites(r.Context(), httpx.ClaimsFromContext(r.Context()).UserID)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	resp := make([]TeamInviteResponse, 0, len(invites))
	for i := range invites {
		resp = append(resp, toInviteResponse(&invites[i]))
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeInviteReference(w, r)
	if !ok {
		return
	}
	info, err := h.teams.AcceptInvite(r.Context(), input)
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toTeamResponse(info))
}

func (h *Handler) DeclineInvite(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeInviteReference(w, r)
	if !ok {
		return
	}
	if err := h.teams.DeclineInvite(r.Context(), input); err != nil {
		writeTeamError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeInviteReference(w http.ResponseWriter, r *http.Request) (ResolveInviteInput, bool) {
	var req teamInviteReferenceRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return ResolveInviteInput{}, false
	}
	input := ResolveInviteInput{UserID: httpx.ClaimsFromContext(r.Context()).UserID, Token: req.Token}
	if req.Token == "" {
		id, err := uuid.Parse(req.InviteID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid invite id")
			return ResolveInviteInput{}, false
		}
		input.InviteID = id
	}
	return input, true
}

func teamIDParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	teamID, err := uuid.Parse(chi.URLParam(r, "teamID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid team id")
		return uuid.Nil, false
	}
	return teamID, true
}

func writeTeamError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		httpx.WriteErrorWithCode(w, http.StatusBadRequest, "invalid input", "invalid_input")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteErrorWithCode(w, http.StatusNotFound, "not found", "not_found")
	case errors.Is(err, domain.ErrVaultAccessDenied):
		httpx.WriteErrorWithCode(w, http.StatusForbidden, "vault access denied", "vault_access_denied")
	case errors.Is(err, domain.ErrInsufficientRole):
		httpx.WriteErrorWithCode(w, http.StatusForbidden, "insufficient permissions", "insufficient_role")
	case errors.Is(err, domain.ErrAlreadyExists):
		httpx.WriteErrorWithCode(w, http.StatusConflict, "already exists", "already_exists")
	case errors.Is(err, domain.ErrInviteExpired):
		httpx.WriteErrorWithCode(w, http.StatusGone, "invite has expired", "invite_expired")
	case errors.Is(err, domain.ErrFeatureDisabled):
		httpx.WriteErrorWithCode(w, http.StatusNotFound, "feature disabled on this server", "feature_disabled")
	case errors.Is(err, domain.ErrQuotaExceeded):
		telemetry.LimitRejection(r.Context(), "quota_exceeded")
		telemetry.AttachTrace(r.Context(), log.Warn()).Msg("storage quota exceeded")
		httpx.WriteErrorWithCode(w, http.StatusInsufficientStorage, "storage quota exceeded", "quota_exceeded")
	case errors.Is(err, domain.ErrFileTooLarge):
		httpx.WriteErrorWithCode(w, http.StatusRequestEntityTooLarge, "payload too large", "file_too_large")
	default:
		if httpx.WriteDomainError(w, err) {
			return
		}
		log.Error().Err(err).Msg("team request failed")
		httpx.WriteInternalError(w)
	}
}
