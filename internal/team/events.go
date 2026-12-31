package team

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/bus"
	"github.com/rs/zerolog/log"
)

func (s *Service) Changed(ctx context.Context, teamID uuid.UUID) {
	s.notifyMembers(ctx, teamID, func(domain.TeamRole) bool { return true })
}

func (s *Service) invitesOfTeamChanged(ctx context.Context, teamID uuid.UUID) {
	s.notifyMembers(ctx, teamID, domain.TeamRole.CanManage)
}

func (s *Service) notifyMembers(ctx context.Context, teamID uuid.UUID, include func(domain.TeamRole) bool) {
	ctx = context.WithoutCancel(ctx)
	members, err := s.teams.ListMembers(ctx, teamID)
	if err != nil {
		log.Warn().Err(err).Str("team_id", teamID.String()).Msg("failed to notify team members")
		return
	}
	users := make([]uuid.UUID, 0, len(members))
	for _, member := range members {
		if include(member.Role) {
			users = append(users, member.UserID)
		}
	}
	bus.PublishTeamChanged(ctx, s.bus, teamID, users...)
}

func (s *Service) inviteeChanged(ctx context.Context, email string) {
	ctx = context.WithoutCancel(ctx)
	user, err := s.users.GetByEmail(ctx, email)
	if err != nil || s.emailTrust.Check(user) != nil {
		return
	}
	bus.PublishInvitesChanged(ctx, s.bus, user.ID)
}
