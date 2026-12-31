package bus

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

const (
	VaultEventMemberJoined      = "member_joined"
	VaultEventMemberRoleChanged = "member_role_changed"
	VaultEventMemberRemoved     = "member_removed"
	VaultEventKeyGranted        = "key_granted"
	VaultEventMemberKeyChanged  = "member_key_changed"
	VaultEventAccessChanged     = "access_changed"
	VaultEventCollabActive      = "collab_active"
	VaultEventCollabInactive    = "collab_inactive"
)

func PublishSignal(ctx context.Context, publisher Bus, signal Signal) {
	if publisher == nil {
		return
	}
	if err := publisher.Publish(context.WithoutCancel(ctx), signal); err != nil {
		log.Warn().Err(err).Str("kind", signal.Kind).Msg("failed to publish signal")
	}
}

func PublishVaultEvent(ctx context.Context, publisher Bus, vaultID uuid.UUID, event string, data map[string]any) {
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	PublishSignal(ctx, publisher, Signal{Kind: KindSSE, VaultID: vaultID, Event: event, Data: payload})
}

func PublishAccessChanged(ctx context.Context, publisher Bus, vaultID, userID uuid.UUID) {
	PublishSignal(ctx, publisher, Signal{Kind: KindAccessChanged, VaultID: vaultID, UserID: userID})
}

func PublishVaultAccessChanged(ctx context.Context, publisher Bus, vaultID uuid.UUID) {
	PublishSignal(ctx, publisher, Signal{Kind: KindVaultAccessChanged, VaultID: vaultID})
}

const (
	AccountEventTeamChanged    = "team_changed"
	AccountEventTeamsChanged   = "teams_changed"
	AccountEventInvitesChanged = "invites_changed"
)

func PublishTeamChanged(ctx context.Context, publisher Bus, teamID uuid.UUID, users ...uuid.UUID) {
	publishAccountEvent(ctx, publisher, AccountEventTeamChanged, map[string]string{"team_id": teamID.String()}, users)
}

func PublishTeamsChanged(ctx context.Context, publisher Bus, users ...uuid.UUID) {
	publishAccountEvent(ctx, publisher, AccountEventTeamsChanged, map[string]string{}, users)
}

func PublishInvitesChanged(ctx context.Context, publisher Bus, users ...uuid.UUID) {
	publishAccountEvent(ctx, publisher, AccountEventInvitesChanged, map[string]string{}, users)
}

func publishAccountEvent(ctx context.Context, publisher Bus, event string, data map[string]string, users []uuid.UUID) {
	if len(users) == 0 {
		return
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	PublishSignal(ctx, publisher, Signal{Kind: KindAccount, Users: users, Event: event, Data: payload})
}
