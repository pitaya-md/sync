package team

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/pages"
	"github.com/rs/zerolog/log"
)

const listedVaults = 3

type teamInvitePreviewVault struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type teamInvitePreviewResponse struct {
	TeamName     string                   `json:"team_name"`
	TeamImageURL string                   `json:"team_image_url,omitempty"`
	InviterName  string                   `json:"inviter_name"`
	Role         string                   `json:"role"`
	MemberCount  int                      `json:"member_count"`
	ExpiresAt    string                   `json:"expires_at"`
	Vaults       []teamInvitePreviewVault `json:"vaults"`
}

func (h *Handler) PreviewInvite(w http.ResponseWriter, r *http.Request) {
	preview, err := h.teams.PreviewInvite(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		writeTeamError(w, r, err)
		return
	}
	vaults := make([]teamInvitePreviewVault, len(preview.Vaults))
	for i, vault := range preview.Vaults {
		vaults[i] = teamInvitePreviewVault{Name: vault.Name, Role: string(vault.Role)}
	}
	httpx.WriteJSON(w, http.StatusOK, teamInvitePreviewResponse{
		TeamName: preview.TeamName, TeamImageURL: preview.TeamImageURL, InviterName: preview.InviterName,
		Role: string(preview.Role), MemberCount: preview.MemberCount, ExpiresAt: preview.ExpiresAt.UTC().Format(time.RFC3339),
		Vaults: vaults,
	})
}

func (h *Handler) InvitePage(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	locale := pages.Locale(r)
	preview, err := h.teams.PreviewInvite(r.Context(), token)
	if err != nil {
		renderInviteFailure(w, r, err)
		return
	}
	membersKey := "invite.members"
	if preview.MemberCount == 1 {
		membersKey = "invite.member"
	}
	link := pages.InviteLink{Kind: pages.TeamInvite, Token: token, PublicURL: h.publicURL}
	pages.Render(w, http.StatusOK, pages.Data{
		Lang:    locale,
		Icon:    "users",
		Title:   pages.Textf(locale, "invite.team.title", preview.InviterName),
		Token:   token,
		Message: vaultsMessage(locale, preview.Vaults),
		Vault: &pages.Vault{
			Name:   preview.TeamName,
			Detail: pages.Textf(locale, membersKey, preview.MemberCount, pages.Role(locale, string(preview.Role))),
		},
		Actions: link.Actions(locale),
		Help:    link.Help(locale),
		Fine:    pages.Textf(locale, "invite.fine", pages.Date(locale, preview.ExpiresAt)),
	})
}

func vaultsMessage(locale string, vaults []domain.TeamInviteVault) string {
	if len(vaults) == 0 {
		return ""
	}
	names := make([]string, 0, listedVaults)
	for _, vault := range vaults[:min(len(vaults), listedVaults)] {
		names = append(names, vault.Name)
	}
	listed := strings.Join(names, ", ")
	if hidden := len(vaults) - len(names); hidden > 0 {
		return pages.Textf(locale, "invite.team.more", listed, hidden)
	}
	return pages.Textf(locale, "invite.team.vaults", listed)
}

func (h *Handler) DeclineInvitePage(w http.ResponseWriter, r *http.Request) {
	locale := pages.Locale(r)
	declined, err := h.teams.DeclineInviteByToken(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		renderInviteFailure(w, r, err)
		return
	}
	pages.Render(w, http.StatusOK, pages.Data{
		Lang:    locale,
		Icon:    "x",
		Tone:    "warn",
		Title:   pages.Text(locale, "invite.declined"),
		Message: pages.Textf(locale, "invite.declined.msg", declined.InviterName),
	})
}

func renderInviteFailure(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrInviteExpired):
		pages.Notice(w, r, http.StatusGone, "invite.unusable", "invite.expired")
	case errors.Is(err, domain.ErrAlreadyExists):
		pages.Notice(w, r, http.StatusGone, "invite.unusable", "invite.team.used")
	case errors.Is(err, domain.ErrNotFound):
		pages.Notice(w, r, http.StatusNotFound, "invite.unusable", "invite.invalid")
	default:
		log.Error().Err(err).Msg("team invite page failed")
		pages.Error(w, r)
	}
}
