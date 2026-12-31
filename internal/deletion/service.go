package deletion

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/bus"
	"github.com/rs/zerolog/log"
)

type Service struct {
	d Deps
}

func NewService(d Deps) *Service {
	return &Service{d: d}
}

type Deps struct {
	Accounts  AccountRepository
	Users     UserRepository
	Vaults    VaultRepository
	Members   VaultMemberRepository
	Keys      VaultKeyRepository
	Access    VaultAccessRepository
	Teams     TeamRepository
	Snapshots SnapshotRepository
	Shares    ShareBlobLister
	Blobs     BlobQueue
	Outbox    EmailOutbox
	Tx        Transactor
	Bus       bus.Bus
	Authz     VaultInvalidator
	Revoker   TokenRevoker

	VerifyPassword func(ctx context.Context, userID uuid.UUID, password, clientIP string) (*domain.User, error)
	RemoveShares   func(ctx context.Context, userID uuid.UUID) error
	RevokeAgents   func(ctx context.Context, userID uuid.UUID) error
	CloseBilling   func(ctx context.Context, userID uuid.UUID, erase func(ctx context.Context) error) error
	HasPlan        func(ctx context.Context, userID uuid.UUID) (bool, error)
}

type Person struct {
	ID    uuid.UUID
	Name  string
	Email string
}

type Shared struct {
	ID        uuid.UUID
	Name      string
	People    int
	NewOwners []Person
}

type Summary struct {
	SharedVaults  []Shared
	SharedTeams   []Shared
	DeletedVaults []string
	DeletedTeams  []string
	PassedVaults  []string
	HasPlan       bool
	InstanceAdmin bool
}

func (s *Service) Preview(ctx context.Context, userID uuid.UUID) (*Summary, error) {
	user, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	planned, err := loader{Service: s}.plan(ctx, userID)
	if err != nil {
		return nil, err
	}
	summary := &Summary{}
	if summary.InstanceAdmin, err = s.holdsServer(ctx, user); err != nil {
		return nil, err
	}
	if s.d.HasPlan != nil {
		if summary.HasPlan, err = s.d.HasPlan(ctx, userID); err != nil {
			return nil, err
		}
	}
	people, err := s.people(ctx, planned)
	if err != nil {
		return nil, err
	}
	for i := range planned.vaults {
		vault := &planned.vaults[i]
		switch vault.fate {
		case fateDecide:
			summary.SharedVaults = append(summary.SharedVaults, Shared{ID: vault.ID, Name: vault.Name, People: len(vault.members), NewOwners: pick(people, vault.eligible)})
		case fateDelete:
			summary.DeletedVaults = append(summary.DeletedVaults, vault.Name)
		case fatePass:
			summary.PassedVaults = append(summary.PassedVaults, vault.Name)
		}
	}
	for i := range planned.teams {
		team := &planned.teams[i]
		switch team.fate {
		case fateDecide:
			summary.SharedTeams = append(summary.SharedTeams, Shared{ID: team.ID, Name: team.Name, People: len(team.members), NewOwners: pick(people, team.members)})
		case fateDelete:
			summary.DeletedTeams = append(summary.DeletedTeams, team.Name)
		}
	}
	return summary, nil
}

func (s *Service) people(ctx context.Context, planned *plan) (map[uuid.UUID]Person, error) {
	var ids []uuid.UUID
	for i := range planned.vaults {
		ids = append(ids, planned.vaults[i].eligible...)
	}
	for i := range planned.teams {
		if planned.teams[i].fate == fateDecide {
			ids = append(ids, planned.teams[i].members...)
		}
	}
	users, err := s.d.Users.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	people := make(map[uuid.UUID]Person, len(users))
	for _, user := range users {
		people[user.ID] = Person{ID: user.ID, Name: user.DisplayName, Email: user.Email}
	}
	return people, nil
}

func pick(people map[uuid.UUID]Person, ids []uuid.UUID) []Person {
	picked := make([]Person, 0, len(ids))
	for _, id := range ids {
		if person, known := people[id]; known {
			picked = append(picked, person)
		}
	}
	return picked
}

func (s *Service) holdsServer(ctx context.Context, user *domain.User) (bool, error) {
	if !user.IsInstanceAdmin {
		return false, nil
	}
	return s.d.Accounts.HasOthers(ctx, user.ID)
}

type DeleteInput struct {
	UserID    uuid.UUID
	Password  string
	ClientIP  string
	Decisions Decisions
}

func (s *Service) Delete(ctx context.Context, input DeleteInput) error {
	checked, err := s.d.VerifyPassword(ctx, input.UserID, input.Password, input.ClientIP)
	if err != nil {
		return err
	}
	planned, err := loader{Service: s}.plan(ctx, input.UserID)
	if err != nil {
		return err
	}
	if err := planned.decide(input.Decisions); err != nil {
		return err
	}

	ctx = context.WithoutCancel(ctx)
	var done *plan
	err = s.closeBilling(ctx, input.UserID, func(ctx context.Context) error {
		done, err = s.erase(ctx, checked, input.Decisions)
		return err
	})
	if err != nil {
		return err
	}
	if done == nil {
		return nil
	}
	s.d.Revoker.RevokeUser(ctx, input.UserID)
	s.announce(ctx, input.UserID, done)
	log.Info().Str("user_id", input.UserID.String()).Msg("account deleted")
	return nil
}

func (s *Service) closeBilling(ctx context.Context, userID uuid.UUID, erase func(ctx context.Context) error) error {
	if s.d.CloseBilling == nil {
		return s.d.Tx.RunInTx(ctx, erase)
	}
	return s.d.CloseBilling(ctx, userID, erase)
}

func (s *Service) erase(ctx context.Context, checked *domain.User, decisions Decisions) (*plan, error) {
	user, err := s.d.Accounts.Lock(ctx, checked.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if user.PasswordHash != checked.PasswordHash {
		return nil, domain.ErrInvalidCredentials
	}
	held, err := s.holdsServer(ctx, user)
	if err != nil {
		return nil, err
	}
	if held {
		return nil, domain.ErrInstanceAdmin
	}
	planned, err := loader{Service: s, lock: true}.plan(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if err := planned.decide(decisions); err != nil {
		return nil, err
	}

	if err := s.d.RemoveShares(ctx, user.ID); err != nil {
		return nil, err
	}
	if err := s.d.RevokeAgents(ctx, user.ID); err != nil {
		return nil, err
	}
	var blobs []string
	if user.AvatarKey != "" {
		blobs = append(blobs, user.AvatarKey)
	}
	for i := range planned.vaults {
		released, err := s.settleVault(ctx, user.ID, &planned.vaults[i])
		if err != nil {
			return nil, err
		}
		blobs = append(blobs, released...)
	}
	for i := range planned.teams {
		released, err := s.settleTeam(ctx, user.ID, &planned.teams[i])
		if err != nil {
			return nil, err
		}
		blobs = append(blobs, released...)
	}
	if err := s.d.Accounts.Erase(ctx, user); err != nil {
		return nil, err
	}
	if len(blobs) > 0 {
		if err := s.d.Blobs.EnqueueDeletion(ctx, blobs...); err != nil {
			return nil, err
		}
	}
	return planned, s.writeEmails(ctx, user, planned)
}

func (s *Service) settleVault(ctx context.Context, userID uuid.UUID, vault *ownedVault) ([]string, error) {
	if vault.fate == fateDelete {
		snapshots, err := s.d.Snapshots.ListBlobKeysByVault(ctx, vault.ID)
		if err != nil {
			return nil, err
		}
		shares, err := s.d.Shares.ListBlobsByVault(ctx, vault.ID)
		if err != nil {
			return nil, err
		}
		return append(snapshots, shares...), s.d.Vaults.Delete(ctx, vault.ID)
	}
	if vault.fate == fatePass {
		if err := s.d.Vaults.TransferOwner(ctx, vault.ID, vault.newOwner); err != nil {
			return nil, err
		}
		if err := s.makeOwner(ctx, vault); err != nil {
			return nil, err
		}
	}
	if err := s.d.Access.RemovePrincipal(ctx, vault.ID, domain.PrincipalUser, userID); err != nil {
		return nil, err
	}
	return nil, s.d.Members.Remove(ctx, vault.ID, userID)
}

func (s *Service) makeOwner(ctx context.Context, vault *ownedVault) error {
	if slices.Contains(vault.members, vault.newOwner) {
		return s.d.Members.UpdateRole(ctx, vault.ID, vault.newOwner, domain.VaultRoleOwner)
	}
	return s.d.Members.Add(ctx, &domain.VaultMember{
		VaultID: vault.ID, UserID: vault.newOwner, Role: domain.VaultRoleOwner, JoinedAt: time.Now(),
	})
}

func (s *Service) settleTeam(ctx context.Context, userID uuid.UUID, team *ownedTeam) ([]string, error) {
	if team.fate == fateDelete {
		var blobs []string
		if team.ImageKey != "" {
			blobs = append(blobs, team.ImageKey)
		}
		return blobs, s.d.Teams.Delete(ctx, team.ID)
	}
	if team.fate == fatePass {
		if err := s.d.Teams.TransferOwner(ctx, team.ID, team.newOwner); err != nil {
			return nil, err
		}
		if err := s.d.Teams.UpdateMemberRole(ctx, team.ID, team.newOwner, domain.TeamRoleOwner); err != nil {
			return nil, err
		}
	}
	return nil, s.d.Teams.RemoveMember(ctx, team.ID, userID)
}

func (s *Service) writeEmails(ctx context.Context, user *domain.User, planned *plan) error {
	if s.d.Outbox == nil {
		return nil
	}
	if err := s.d.Outbox.Enqueue(ctx, &domain.OutboxEmail{
		To: user.Email, Template: domain.EmailTemplateAccountDeleted, Locale: user.Locale,
		Data: map[string]string{"DisplayName": user.DisplayNameOrEmail()},
	}); err != nil {
		return err
	}
	type gift struct {
		owner      uuid.UUID
		kind, name string
	}
	var gifts []gift
	var owners []uuid.UUID
	for i := range planned.vaults {
		if vault := &planned.vaults[i]; vault.fate == fatePass {
			gifts, owners = append(gifts, gift{vault.newOwner, "vault", vault.Name}), append(owners, vault.newOwner)
		}
	}
	for i := range planned.teams {
		if team := &planned.teams[i]; team.fate == fatePass {
			gifts, owners = append(gifts, gift{team.newOwner, "team", team.Name}), append(owners, team.newOwner)
		}
	}
	found, err := s.d.Users.ListByIDs(ctx, owners)
	if err != nil {
		return err
	}
	receivers := make(map[uuid.UUID]*domain.User, len(found))
	for i := range found {
		receivers[found[i].ID] = &found[i]
	}
	for _, given := range gifts {
		receiver, known := receivers[given.owner]
		if !known {
			return domain.ErrOwnershipPending
		}
		if err := s.d.Outbox.Enqueue(ctx, &domain.OutboxEmail{
			To: receiver.Email, Template: domain.EmailTemplateOwnershipReceived, Locale: receiver.Locale,
			Data: map[string]string{
				"DisplayName": receiver.DisplayNameOrEmail(), "PreviousOwner": user.DisplayNameOrEmail(),
				"Kind": given.kind, "Name": given.name,
			},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) announce(ctx context.Context, userID uuid.UUID, done *plan) {
	for i := range done.vaults {
		vault := &done.vaults[i]
		s.d.Authz.InvalidateVault(vault.ID)
		bus.PublishAccessChanged(ctx, s.d.Bus, vault.ID, userID)
		if vault.fate == fateDelete {
			for _, member := range vault.members {
				bus.PublishAccessChanged(ctx, s.d.Bus, vault.ID, member)
			}
		}
		if vault.fate == fatePass {
			bus.PublishAccessChanged(ctx, s.d.Bus, vault.ID, vault.newOwner)
		}
		bus.PublishVaultAccessChanged(ctx, s.d.Bus, vault.ID)
		if vault.fate == fatePass {
			bus.PublishVaultEvent(ctx, s.d.Bus, vault.ID, bus.VaultEventMemberRoleChanged, map[string]any{
				"user_id": vault.newOwner.String(), "role": string(domain.VaultRoleOwner),
			})
		}
		if vault.fate != fateDelete {
			bus.PublishVaultEvent(ctx, s.d.Bus, vault.ID, bus.VaultEventMemberRemoved, map[string]any{"user_id": userID.String()})
		}
	}
	for i := range done.teams {
		team := &done.teams[i]
		if team.fate == fateDelete {
			bus.PublishTeamsChanged(ctx, s.d.Bus, team.members...)
			continue
		}
		bus.PublishTeamChanged(ctx, s.d.Bus, team.ID, team.members...)
	}
}
