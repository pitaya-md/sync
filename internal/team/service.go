package team

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/authz"
	"github.com/pitaya-md/sync/internal/platform/bus"
	"github.com/pitaya-md/sync/internal/platform/secret"
)

const inviteTTL = 7 * 24 * time.Hour

type Service struct {
	teams             Repository
	users             UserRepository
	vaults            VaultRepository
	members           VaultMemberRepository
	keys              VaultKeyRepository
	access            AccessRepository
	tx                Transactor
	outbox            EmailOutboxRepository
	bus               bus.Bus
	authz             *authz.Authorizer
	publicURL         string
	guestsEnabled     bool
	onMemberLost      func(ctx context.Context, vaultID, userID uuid.UUID) error
	images            ImageProcessor
	blobs             BlobStorage
	blobQueue         BlobQueue
	ownerStorageLimit func(ctx context.Context, ownerID uuid.UUID) (int64, error)
	emailTrust        domain.EmailTrust
}

type Deps struct {
	Teams             Repository
	Users             UserRepository
	Vaults            VaultRepository
	Members           VaultMemberRepository
	Keys              VaultKeyRepository
	Access            AccessRepository
	Tx                Transactor
	Outbox            EmailOutboxRepository
	Bus               bus.Bus
	Authz             *authz.Authorizer
	PublicURL         string
	GuestsEnabled     bool
	OnMemberLost      func(ctx context.Context, vaultID, userID uuid.UUID) error
	Images            ImageProcessor
	Blobs             BlobStorage
	BlobQueue         BlobQueue
	OwnerStorageLimit func(ctx context.Context, ownerID uuid.UUID) (int64, error)
	EmailTrust        domain.EmailTrust
}

func NewService(d Deps) *Service {
	return &Service{
		teams: d.Teams, users: d.Users, vaults: d.Vaults, members: d.Members, keys: d.Keys,
		access: d.Access, tx: d.Tx, outbox: d.Outbox, bus: d.Bus, authz: d.Authz,
		publicURL: d.PublicURL, guestsEnabled: d.GuestsEnabled, onMemberLost: d.OnMemberLost,
		images: d.Images, blobs: d.Blobs, blobQueue: d.BlobQueue, ownerStorageLimit: d.OwnerStorageLimit, emailTrust: d.EmailTrust,
	}
}

type Info struct {
	ID        uuid.UUID
	Name      string
	OwnerID   uuid.UUID
	ImageURL  string
	Role      domain.TeamRole
	CreatedAt time.Time
	UpdatedAt time.Time
}

type MemberInfo struct {
	UserID      uuid.UUID
	Email       string
	DisplayName string
	AvatarURL   string
	Role        domain.TeamRole
	CreatedAt   time.Time
}

type InviteInfo struct {
	ID           uuid.UUID
	TeamID       uuid.UUID
	TeamName     string
	InviterID    uuid.UUID
	InviterName  string
	InviteeEmail string
	Role         domain.TeamRole
	Token        string
	URL          string
	ExpiresAt    time.Time
	CreatedAt    time.Time
	Vaults       []domain.TeamInviteVault
}

func (s *Service) RequireManager(ctx context.Context, teamID, userID uuid.UUID) error {
	member, err := s.teams.GetMember(ctx, teamID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrInsufficientRole
		}
		return err
	}
	if !member.Role.CanManage() {
		return domain.ErrInsufficientRole
	}
	return nil
}

func (s *Service) EnsureMember(ctx context.Context, teamID, userID uuid.UUID) error {
	_, err := s.teams.GetMember(ctx, teamID, userID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if err := s.teams.AddMember(ctx, &domain.TeamMember{
		TeamID: teamID, UserID: userID, Role: domain.TeamRoleMember, CreatedAt: time.Now(),
	}); err != nil {
		return err
	}
	bus.PublishTeamsChanged(ctx, s.bus, userID)
	s.Changed(ctx, teamID)
	return nil
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, name string) (*Info, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.ErrInvalidInput
	}
	now := time.Now()
	team := &domain.Team{ID: uuid.New(), Name: name, OwnerID: userID, CreatedAt: now, UpdatedAt: now}
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.teams.Create(ctx, team); err != nil {
			return err
		}
		return s.teams.AddMember(ctx, &domain.TeamMember{
			TeamID: team.ID, UserID: userID, Role: domain.TeamRoleOwner, CreatedAt: now,
		})
	})
	if err != nil {
		return nil, err
	}
	bus.PublishTeamsChanged(ctx, s.bus, userID)
	return teamInfo(team, domain.TeamRoleOwner), nil
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Info, error) {
	teams, roles, err := s.teams.ListForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(teams))
	for i := range teams {
		out = append(out, *teamInfo(&teams[i], roles[i]))
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, userID, teamID uuid.UUID) (*Info, error) {
	member, err := s.requireMember(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	return teamInfo(team, member.Role), nil
}

func teamInfo(team *domain.Team, role domain.TeamRole) *Info {
	return &Info{ID: team.ID, Name: team.Name, OwnerID: team.OwnerID, ImageURL: team.ImageURL(), Role: role, CreatedAt: team.CreatedAt, UpdatedAt: team.UpdatedAt}
}

func (s *Service) Update(ctx context.Context, userID, teamID uuid.UUID, name string) (*Info, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.ErrInvalidInput
	}
	if err := s.RequireManager(ctx, teamID, userID); err != nil {
		return nil, err
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	team.Name = name
	team.UpdatedAt = time.Now()
	if err := s.teams.Update(ctx, team); err != nil {
		return nil, err
	}
	s.Changed(ctx, teamID)
	return s.Get(ctx, userID, teamID)
}

func (s *Service) Delete(ctx context.Context, userID, teamID uuid.UUID) error {
	member, err := s.requireMember(ctx, teamID, userID)
	if err != nil {
		return err
	}
	if member.Role != domain.TeamRoleOwner {
		return domain.ErrInsufficientRole
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return err
	}
	members, err := s.teams.ListMembers(ctx, teamID)
	if err != nil {
		return err
	}
	invites, err := s.teams.ListPendingInvites(ctx, teamID)
	if err != nil {
		return err
	}
	if err := s.teams.Delete(ctx, teamID); err != nil {
		return err
	}
	users := make([]uuid.UUID, len(members))
	for i := range members {
		users[i] = members[i].UserID
	}
	bus.PublishTeamsChanged(ctx, s.bus, users...)
	for i := range invites {
		s.inviteeChanged(ctx, invites[i].InviteeEmail)
	}
	s.releaseBlob(ctx, team.ImageKey)
	return nil
}

func (s *Service) ListMembers(ctx context.Context, userID, teamID uuid.UUID) ([]MemberInfo, error) {
	if _, err := s.requireMember(ctx, teamID, userID); err != nil {
		return nil, err
	}
	members, err := s.teams.ListMembers(ctx, teamID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	users, err := s.users.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]domain.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	out := make([]MemberInfo, 0, len(members))
	for _, m := range members {
		user := byID[m.UserID]
		out = append(out, MemberInfo{
			UserID: m.UserID, Email: user.Email, DisplayName: user.DisplayName, AvatarURL: user.AvatarURL(),
			Role: m.Role, CreatedAt: m.CreatedAt,
		})
	}
	return out, nil
}

func (s *Service) UpdateMemberRole(ctx context.Context, actorID, teamID, userID uuid.UUID, role domain.TeamRole) error {
	if role != domain.TeamRoleAdmin && role != domain.TeamRoleMember {
		return domain.ErrInvalidInput
	}
	actor, err := s.requireMember(ctx, teamID, actorID)
	if err != nil {
		return err
	}
	if actor.Role != domain.TeamRoleOwner {
		return domain.ErrInsufficientRole
	}
	target, err := s.teams.GetMember(ctx, teamID, userID)
	if err != nil {
		return err
	}
	if target.Role == domain.TeamRoleOwner {
		return domain.ErrInvalidInput
	}
	if err := s.teams.UpdateMemberRole(ctx, teamID, userID, role); err != nil {
		return err
	}
	s.Changed(ctx, teamID)
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, actorID, teamID, userID uuid.UUID) error {
	actor, err := s.requireMember(ctx, teamID, actorID)
	if err != nil {
		return err
	}
	target, err := s.teams.GetMember(ctx, teamID, userID)
	if err != nil {
		return err
	}
	if target.Role == domain.TeamRoleOwner {
		return domain.ErrInvalidInput
	}
	if actorID != userID && !actor.Role.CanManage() {
		return domain.ErrInsufficientRole
	}
	if actorID != userID && actor.Role == domain.TeamRoleAdmin && target.Role == domain.TeamRoleAdmin {
		return domain.ErrInsufficientRole
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return err
	}
	vaults, err := s.vaults.ListByTeam(ctx, teamID)
	if err != nil {
		return err
	}
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		for i := range vaults {
			if err := s.dropVaultMember(ctx, team, &vaults[i], userID); err != nil {
				return err
			}
		}
		return s.teams.RemoveMember(ctx, teamID, userID)
	})
	if err != nil {
		return err
	}
	for i := range vaults {
		s.publishVaultLoss(ctx, vaults[i].ID, userID)
	}
	bus.PublishTeamsChanged(ctx, s.bus, userID)
	s.Changed(ctx, teamID)
	return nil
}

type AddVaultMemberInput struct {
	ActorID uuid.UUID
	TeamID  uuid.UUID
	VaultID uuid.UUID
	UserID  uuid.UUID
	Role    domain.VaultRole
}

func (s *Service) AddVaultMember(ctx context.Context, input AddVaultMemberInput) error {
	if !input.Role.Valid() || input.Role == domain.VaultRoleOwner {
		return domain.ErrInvalidInput
	}
	if err := s.RequireManager(ctx, input.TeamID, input.ActorID); err != nil {
		return err
	}
	if _, err := s.teams.GetMember(ctx, input.TeamID, input.UserID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrInvalidInput
		}
		return err
	}
	vault, err := s.teamVault(ctx, input.TeamID, input.VaultID)
	if err != nil {
		return err
	}
	if input.Role == domain.VaultRoleGuest {
		if !s.guestsEnabled || !vault.AllowGuests {
			return domain.ErrFeatureDisabled
		}
	}
	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return err
	}
	if !vault.AllowsEmail(user.Email) {
		return domain.ErrDomainNotAllowed
	}
	if _, err := s.members.GetByVaultAndUser(ctx, input.VaultID, input.UserID); err == nil {
		return domain.ErrAlreadyExists
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if err := s.members.Add(ctx, &domain.VaultMember{
		VaultID: input.VaultID, UserID: input.UserID, Role: input.Role, JoinedAt: time.Now(),
	}); err != nil {
		return err
	}
	s.publishVaultJoin(ctx, input.VaultID, input.UserID, input.Role)
	s.Changed(ctx, input.TeamID)
	return nil
}

type CreateInviteInput struct {
	ID           uuid.UUID
	ActorID      uuid.UUID
	TeamID       uuid.UUID
	InviteeEmail string
	Role         domain.TeamRole
	Vaults       []InviteVaultInput
}

func (s *Service) CreateInvite(ctx context.Context, input CreateInviteInput) (*InviteInfo, error) {
	input.InviteeEmail = domain.NormalizeEmail(input.InviteeEmail)
	if input.Role == "" {
		input.Role = domain.TeamRoleMember
	}
	if !domain.ValidEmail(input.InviteeEmail) || (input.Role != domain.TeamRoleAdmin && input.Role != domain.TeamRoleMember) {
		return nil, domain.ErrInvalidInput
	}
	if err := s.RequireManager(ctx, input.TeamID, input.ActorID); err != nil {
		return nil, err
	}
	if input.Role == domain.TeamRoleAdmin {
		actor, err := s.teams.GetMember(ctx, input.TeamID, input.ActorID)
		if err != nil {
			return nil, err
		}
		if actor.Role != domain.TeamRoleOwner {
			return nil, domain.ErrInsufficientRole
		}
	}
	team, err := s.teams.GetByID(ctx, input.TeamID)
	if err != nil {
		return nil, err
	}
	if input.ID != uuid.Nil {
		if existing, err := s.teams.GetInvite(ctx, input.ID); err == nil {
			return s.replayInvite(ctx, existing, input, team)
		}
	}
	inviteVaults, err := s.inviteVaults(ctx, input)
	if err != nil {
		return nil, err
	}
	invitee, err := s.users.GetByEmail(ctx, input.InviteeEmail)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if invitee != nil {
		if _, err := s.teams.GetMember(ctx, input.TeamID, invitee.ID); err == nil {
			return nil, domain.ErrAlreadyExists
		}
	}
	pending, err := s.teams.PendingInviteExists(ctx, input.TeamID, input.InviteeEmail)
	if err != nil {
		return nil, err
	}
	if pending {
		return nil, domain.ErrAlreadyExists
	}
	inviter, err := s.users.GetByID(ctx, input.ActorID)
	if err != nil {
		return nil, err
	}
	rawToken, tokenHash, err := secret.New()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	invite := &domain.TeamInvite{
		ID: input.ID, TeamID: input.TeamID, InviterID: input.ActorID, InviteeEmail: input.InviteeEmail,
		Role: input.Role, TokenHash: tokenHash, ExpiresAt: now.Add(inviteTTL), CreatedAt: now, Vaults: inviteVaults,
	}
	if invite.ID == uuid.Nil {
		invite.ID = uuid.New()
	}
	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.teams.CreateInvite(ctx, invite); err != nil {
			return err
		}
		locale := inviter.Locale
		if invitee != nil {
			locale = invitee.Locale
		}
		return s.enqueueInviteEmail(ctx, invite, team, inviter, locale, rawToken)
	}); err != nil {
		return nil, err
	}
	s.inviteeChanged(ctx, invite.InviteeEmail)
	s.invitesOfTeamChanged(ctx, invite.TeamID)
	info := toInviteInfo(invite, team.Name)
	info.InviterName = inviter.DisplayNameOrEmail()
	info.Token = rawToken
	info.URL = s.inviteURL(rawToken)
	return info, nil
}

func (s *Service) replayInvite(ctx context.Context, existing *domain.TeamInvite, input CreateInviteInput, team *domain.Team) (*InviteInfo, error) {
	if existing.TeamID != input.TeamID || existing.InviterID != input.ActorID || existing.InviteeEmail != input.InviteeEmail || existing.Role != input.Role {
		return nil, domain.ErrAlreadyExists
	}
	if existing.Accepted {
		return nil, domain.ErrAlreadyExists
	}
	if time.Now().After(existing.ExpiresAt) {
		return nil, domain.ErrInviteExpired
	}
	vaults, err := s.teams.ListInviteVaults(ctx, []uuid.UUID{existing.ID})
	if err != nil {
		return nil, err
	}
	existing.Vaults = vaults[existing.ID]
	if !sameInviteVaults(existing.Vaults, input.Vaults) {
		return nil, domain.ErrAlreadyExists
	}
	rawToken, tokenHash, err := secret.New()
	if err != nil {
		return nil, err
	}
	inviter, err := s.users.GetByID(ctx, input.ActorID)
	if err != nil {
		return nil, err
	}
	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.teams.RotateInviteToken(ctx, existing.ID, tokenHash); err != nil {
			return err
		}
		return s.enqueueInviteEmail(ctx, existing, team, inviter, inviter.Locale, rawToken)
	}); err != nil {
		return nil, err
	}
	info := toInviteInfo(existing, team.Name)
	info.InviterName = inviter.DisplayNameOrEmail()
	info.Token = rawToken
	info.URL = s.inviteURL(rawToken)
	return info, nil
}

func (s *Service) ListInvites(ctx context.Context, actorID, teamID uuid.UUID) ([]InviteInfo, error) {
	if err := s.RequireManager(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	invites, err := s.teams.ListPendingInvites(ctx, teamID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(invites))
	for i := range invites {
		ids[i] = invites[i].ID
	}
	vaults, err := s.teams.ListInviteVaults(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]InviteInfo, 0, len(invites))
	for i := range invites {
		invites[i].Vaults = vaults[invites[i].ID]
		out = append(out, *toInviteInfo(&invites[i], team.Name))
	}
	return out, nil
}

func (s *Service) ListMyInvites(ctx context.Context, userID uuid.UUID) ([]InviteInfo, error) {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if s.emailTrust.Check(user) != nil {
		return []InviteInfo{}, nil
	}
	details, err := s.teams.ListPendingInvitesForEmail(ctx, domain.NormalizeEmail(user.Email))
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(details))
	for i := range details {
		ids[i] = details[i].ID
	}
	vaults, err := s.teams.ListInviteVaults(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]InviteInfo, 0, len(details))
	for i := range details {
		details[i].Vaults = vaults[details[i].ID]
		info := toInviteInfo(&details[i].TeamInvite, details[i].TeamName)
		info.InviterName = details[i].InviterName
		if info.InviterName == "" {
			info.InviterName = details[i].InviterEmail
		}
		out = append(out, *info)
	}
	return out, nil
}

type ResolveInviteInput struct {
	UserID   uuid.UUID
	InviteID uuid.UUID
	Token    string
}

func (s *Service) AcceptInvite(ctx context.Context, input ResolveInviteInput) (*Info, error) {
	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return nil, err
	}
	var teamID uuid.UUID
	var inviteeEmail string
	var opened []domain.TeamInviteVault
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		invite, err := s.resolveInvite(ctx, input, user)
		if err != nil {
			return err
		}
		if err := s.EnsureMember(ctx, invite.TeamID, input.UserID); err != nil {
			return err
		}
		member, err := s.teams.GetMember(ctx, invite.TeamID, input.UserID)
		if err != nil {
			return err
		}
		if invite.Role == domain.TeamRoleAdmin && member.Role == domain.TeamRoleMember {
			if err := s.teams.UpdateMemberRole(ctx, invite.TeamID, input.UserID, domain.TeamRoleAdmin); err != nil {
				return err
			}
		}
		if err := s.teams.AcceptInvite(ctx, invite.ID); err != nil {
			return err
		}
		teamID, inviteeEmail = invite.TeamID, invite.InviteeEmail
		opened, err = s.openInviteVaults(ctx, invite, user)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, vault := range opened {
		s.publishVaultJoin(ctx, vault.VaultID, input.UserID, vault.Role)
	}
	s.inviteeChanged(ctx, inviteeEmail)
	s.Changed(ctx, teamID)
	return s.Get(ctx, input.UserID, teamID)
}

type InvitePreview struct {
	TeamName     string
	TeamImageURL string
	InviterName  string
	Role         domain.TeamRole
	MemberCount  int
	ExpiresAt    time.Time
	Vaults       []domain.TeamInviteVault
}

func (s *Service) PreviewInvite(ctx context.Context, rawToken string) (*InvitePreview, error) {
	invite, err := s.usableInviteByToken(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	team, err := s.teams.GetByID(ctx, invite.TeamID)
	if err != nil {
		return nil, err
	}
	inviter, err := s.users.GetByID(ctx, invite.InviterID)
	if err != nil {
		return nil, err
	}
	members, err := s.teams.ListMembers(ctx, invite.TeamID)
	if err != nil {
		return nil, err
	}
	vaults, err := s.teams.ListInviteVaults(ctx, []uuid.UUID{invite.ID})
	if err != nil {
		return nil, err
	}
	return &InvitePreview{
		TeamName: team.Name, TeamImageURL: team.ImageURL(), InviterName: inviter.DisplayNameOrEmail(),
		Role: invite.Role, MemberCount: len(members), ExpiresAt: invite.ExpiresAt,
		Vaults: vaults[invite.ID],
	}, nil
}

type DeclinedInvite struct {
	InviterName string
}

func (s *Service) DeclineInviteByToken(ctx context.Context, rawToken string) (*DeclinedInvite, error) {
	invite, err := s.usableInviteByToken(ctx, rawToken)
	if err != nil {
		return nil, err
	}
	return s.decline(ctx, invite)
}

func (s *Service) DeclineInvite(ctx context.Context, input ResolveInviteInput) error {
	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return err
	}
	invite, err := s.resolveInvite(ctx, input, user)
	if err != nil {
		return err
	}
	_, err = s.decline(ctx, invite)
	return err
}

func (s *Service) decline(ctx context.Context, invite *domain.TeamInvite) (*DeclinedInvite, error) {
	team, err := s.teams.GetByID(ctx, invite.TeamID)
	if err != nil {
		return nil, err
	}
	inviter, err := s.users.GetByID(ctx, invite.InviterID)
	if err != nil {
		return nil, err
	}
	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.teams.DeleteInvite(ctx, invite.ID); err != nil {
			return err
		}
		if s.outbox == nil {
			return nil
		}
		return s.outbox.Enqueue(ctx, &domain.OutboxEmail{
			To: inviter.Email, Template: domain.EmailTemplateTeamInviteDeclined, Locale: inviter.Locale,
			Data: map[string]string{
				"DisplayName":  inviter.DisplayNameOrEmail(),
				"InviteeEmail": invite.InviteeEmail,
				"TeamName":     team.Name,
			},
		})
	}); err != nil {
		return nil, err
	}
	s.inviteeChanged(ctx, invite.InviteeEmail)
	s.invitesOfTeamChanged(ctx, invite.TeamID)
	return &DeclinedInvite{InviterName: inviter.DisplayNameOrEmail()}, nil
}

func (s *Service) DeleteInvite(ctx context.Context, actorID, teamID, inviteID uuid.UUID) error {
	if err := s.RequireManager(ctx, teamID, actorID); err != nil {
		return err
	}
	invite, err := s.teams.GetInvite(ctx, inviteID)
	if err != nil {
		return err
	}
	if invite.TeamID != teamID {
		return domain.ErrNotFound
	}
	if err := s.teams.DeleteInvite(ctx, inviteID); err != nil {
		return err
	}
	s.inviteeChanged(ctx, invite.InviteeEmail)
	s.invitesOfTeamChanged(ctx, teamID)
	return nil
}

func (s *Service) requireMember(ctx context.Context, teamID, userID uuid.UUID) (*domain.TeamMember, error) {
	member, err := s.teams.GetMember(ctx, teamID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrVaultAccessDenied
		}
		return nil, err
	}
	return member, nil
}

func (s *Service) dropVaultMember(ctx context.Context, team *domain.Team, vault *domain.Vault, userID uuid.UUID) error {
	member, err := s.members.GetByVaultAndUser(ctx, vault.ID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}
	if member.Role == domain.VaultRoleOwner {
		if err := s.vaults.TransferOwner(ctx, vault.ID, team.OwnerID); err != nil {
			return err
		}
		if _, err := s.members.GetByVaultAndUser(ctx, vault.ID, team.OwnerID); err != nil {
			if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if err := s.members.Add(ctx, &domain.VaultMember{
				VaultID: vault.ID, UserID: team.OwnerID, Role: domain.VaultRoleOwner, JoinedAt: time.Now(),
			}); err != nil {
				return err
			}
		} else if err := s.members.UpdateRole(ctx, vault.ID, team.OwnerID, domain.VaultRoleOwner); err != nil {
			return err
		}
	}
	if s.access != nil {
		if err := s.access.RemovePrincipal(ctx, vault.ID, domain.PrincipalUser, userID); err != nil {
			return err
		}
	}
	if err := s.members.Remove(ctx, vault.ID, userID); err != nil {
		return err
	}
	if s.keys != nil {
		if err := s.keys.Delete(ctx, vault.ID, userID); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	if s.onMemberLost != nil {
		return s.onMemberLost(ctx, vault.ID, userID)
	}
	return nil
}

func (s *Service) publishVaultJoin(ctx context.Context, vaultID, userID uuid.UUID, role domain.VaultRole) {
	ctx = context.WithoutCancel(ctx)
	if s.authz != nil {
		s.authz.InvalidateVault(vaultID)
	}
	bus.PublishVaultEvent(ctx, s.bus, vaultID, bus.VaultEventMemberJoined, map[string]any{
		"user_id": userID.String(),
		"role":    string(role),
	})
	bus.PublishVaultAccessChanged(ctx, s.bus, vaultID)
}

func (s *Service) publishVaultLoss(ctx context.Context, vaultID, userID uuid.UUID) {
	s.publishVaultAccess(ctx, vaultID, userID, bus.VaultEventMemberRemoved, map[string]any{"user_id": userID.String()})
}

func (s *Service) publishVaultAccess(ctx context.Context, vaultID, userID uuid.UUID, event string, data map[string]any) {
	ctx = context.WithoutCancel(ctx)
	if s.authz != nil {
		s.authz.InvalidateVault(vaultID)
	}
	bus.PublishAccessChanged(ctx, s.bus, vaultID, userID)
	bus.PublishVaultAccessChanged(ctx, s.bus, vaultID)
	bus.PublishVaultEvent(ctx, s.bus, vaultID, event, data)
}

func (s *Service) resolveInvite(ctx context.Context, input ResolveInviteInput, user *domain.User) (*domain.TeamInvite, error) {
	if input.Token != "" {
		return s.usableInviteByToken(ctx, input.Token)
	}
	if err := s.emailTrust.Check(user); err != nil {
		return nil, err
	}
	invite, err := s.teams.GetInvite(ctx, input.InviteID)
	if err != nil {
		return nil, err
	}
	if domain.NormalizeEmail(invite.InviteeEmail) != domain.NormalizeEmail(user.Email) {
		return nil, domain.ErrVaultAccessDenied
	}
	return usableInvite(invite)
}

func (s *Service) usableInviteByToken(ctx context.Context, rawToken string) (*domain.TeamInvite, error) {
	if rawToken == "" {
		return nil, domain.ErrNotFound
	}
	invite, err := s.teams.GetInviteByTokenHash(ctx, secret.Hash(rawToken))
	if err != nil {
		return nil, err
	}
	return usableInvite(invite)
}

func usableInvite(invite *domain.TeamInvite) (*domain.TeamInvite, error) {
	if invite.Accepted {
		return nil, domain.ErrAlreadyExists
	}
	if time.Now().After(invite.ExpiresAt) {
		return nil, domain.ErrInviteExpired
	}
	return invite, nil
}

func (s *Service) enqueueInviteEmail(ctx context.Context, invite *domain.TeamInvite, team *domain.Team, inviter *domain.User, locale, rawToken string) error {
	if s.outbox == nil {
		return nil
	}
	return s.outbox.Enqueue(ctx, &domain.OutboxEmail{
		To: invite.InviteeEmail, Template: domain.EmailTemplateTeamInvite, Locale: locale,
		Data: map[string]string{
			"InviterName": inviter.DisplayNameOrEmail(),
			"TeamName":    team.Name,
			"Role":        string(invite.Role),
			"Link":        s.inviteURL(rawToken),
			"Token":       rawToken,
			"ExpiresAt":   invite.ExpiresAt.UTC().Format("2006-01-02"),
		},
	})
}

func (s *Service) inviteURL(rawToken string) string {
	return s.publicURL + "/team-invite/" + rawToken
}

func toInviteInfo(inv *domain.TeamInvite, teamName string) *InviteInfo {
	return &InviteInfo{
		ID: inv.ID, TeamID: inv.TeamID, TeamName: teamName, InviterID: inv.InviterID,
		InviteeEmail: inv.InviteeEmail, Role: inv.Role, ExpiresAt: inv.ExpiresAt, CreatedAt: inv.CreatedAt, Vaults: inv.Vaults,
	}
}
