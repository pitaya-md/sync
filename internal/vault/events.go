package vault

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/bus"
)

func notifyTeam(ctx context.Context, teams TeamDirectory, teamID *uuid.UUID) {
	if teams != nil && teamID != nil {
		teams.Changed(ctx, *teamID)
	}
}

func (s *MemberService) notifyTeam(ctx context.Context, vaultID uuid.UUID) {
	if s.teams == nil {
		return
	}
	if vault, err := s.vaults.GetByID(ctx, vaultID); err == nil {
		notifyTeam(ctx, s.teams, vault.TeamID)
	}
}

func (s *InviteService) inviteeChanged(ctx context.Context, email string) {
	ctx = context.WithoutCancel(ctx)
	user, err := s.users.GetByEmail(ctx, email)
	if err != nil || s.emailTrust.Check(user) != nil {
		return
	}
	bus.PublishInvitesChanged(ctx, s.bus, user.ID)
}
