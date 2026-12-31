package deletion

import (
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type Decision struct {
	ID       uuid.UUID
	NewOwner uuid.UUID
}

type Decisions struct {
	Vaults []Decision
	Teams  []Decision
}

type fate int

const (
	fateDecide fate = iota
	fateDelete
	fatePass
	fateLeave
)

type ownedVault struct {
	domain.Vault
	members  []uuid.UUID
	eligible []uuid.UUID
	fate     fate
	newOwner uuid.UUID
}

type ownedTeam struct {
	domain.Team
	members  []uuid.UUID
	fate     fate
	newOwner uuid.UUID
}

type plan struct {
	vaults []ownedVault
	teams  []ownedTeam
}

type loader struct {
	*Service
	lock bool
}

func (l loader) plan(ctx context.Context, userID uuid.UUID) (*plan, error) {
	out := &plan{}
	teams, _, err := l.d.Teams.ListForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(teams, func(a, b domain.Team) int { return cmp.Compare(a.ID.String(), b.ID.String()) })
	teamOwners := make(map[uuid.UUID]uuid.UUID, len(teams))
	for i := range teams {
		team := &teams[i]
		if l.lock {
			if team, err = l.d.Teams.GetForUpdate(ctx, team.ID); err != nil {
				return nil, err
			}
		}
		teamOwners[team.ID] = team.OwnerID
		planned, err := l.team(ctx, team, userID)
		if err != nil {
			return nil, err
		}
		out.teams = append(out.teams, *planned)
	}

	summaries, err := l.d.Vaults.ListSummariesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(summaries, func(a, b domain.VaultSummary) int { return cmp.Compare(a.ID.String(), b.ID.String()) })
	for i := range summaries {
		vault := &summaries[i].Vault
		if l.lock {
			if vault, err = l.d.Vaults.GetForUpdate(ctx, vault.ID); err != nil {
				return nil, err
			}
		}
		planned, err := l.vault(ctx, vault, userID, teamOwners)
		if err != nil {
			return nil, err
		}
		out.vaults = append(out.vaults, *planned)
	}
	return out, nil
}

func (l loader) team(ctx context.Context, team *domain.Team, userID uuid.UUID) (*ownedTeam, error) {
	members, err := l.d.Teams.ListMembers(ctx, team.ID)
	if err != nil {
		return nil, err
	}
	planned := &ownedTeam{Team: *team, fate: fateLeave}
	for _, member := range members {
		if member.UserID != userID {
			planned.members = append(planned.members, member.UserID)
		}
	}
	if team.OwnerID == userID {
		planned.fate = fateDecide
		if len(planned.members) == 0 {
			planned.fate = fateDelete
		}
	}
	return planned, nil
}

func (l loader) vault(ctx context.Context, vault *domain.Vault, userID uuid.UUID, teamOwners map[uuid.UUID]uuid.UUID) (*ownedVault, error) {
	members, err := l.d.Members.ListByVaultID(ctx, vault.ID)
	if err != nil {
		return nil, err
	}
	planned := &ownedVault{Vault: *vault, fate: fateLeave}
	for _, member := range members {
		if member.UserID != userID {
			planned.members = append(planned.members, member.UserID)
		}
	}
	if vault.OwnerID != userID {
		return planned, nil
	}
	private := vault.EncryptionMode != domain.EncryptionManaged
	if vault.TeamID != nil && (len(planned.members) > 0 || !private) {
		if owner := teamOwners[*vault.TeamID]; owner != uuid.Nil && owner != userID {
			planned.fate, planned.newOwner = fatePass, owner
			return planned, nil
		}
	}
	if len(planned.members) == 0 {
		planned.fate = fateDelete
		return planned, nil
	}
	planned.fate = fateDecide
	opens := make(map[uuid.UUID]bool, len(members))
	if private {
		keys, err := l.d.Keys.ListByVaultID(ctx, vault.ID)
		if err != nil {
			return nil, err
		}
		for _, key := range keys {
			opens[key.UserID] = true
		}
	}
	for _, member := range members {
		if member.UserID != userID && member.Role != domain.VaultRoleGuest && (!private || opens[member.UserID]) {
			planned.eligible = append(planned.eligible, member.UserID)
		}
	}
	return planned, nil
}

func (p *plan) decide(decisions Decisions) error {
	vaults, err := byID(decisions.Vaults)
	if err != nil {
		return err
	}
	teams, err := byID(decisions.Teams)
	if err != nil {
		return err
	}
	for i := range p.vaults {
		vault := &p.vaults[i]
		if err := settle(&vault.fate, &vault.newOwner, vault.ID, vault.eligible, vaults); err != nil {
			return err
		}
	}
	for i := range p.teams {
		team := &p.teams[i]
		if err := settle(&team.fate, &team.newOwner, team.ID, team.members, teams); err != nil {
			return err
		}
	}
	if len(vaults)+len(teams) > 0 {
		return domain.ErrOwnershipPending
	}
	return nil
}

func byID(decisions []Decision) (map[uuid.UUID]uuid.UUID, error) {
	chosen := make(map[uuid.UUID]uuid.UUID, len(decisions))
	for _, decision := range decisions {
		if _, repeated := chosen[decision.ID]; repeated {
			return nil, domain.ErrInvalidInput
		}
		chosen[decision.ID] = decision.NewOwner
	}
	return chosen, nil
}

func settle(current *fate, owner *uuid.UUID, id uuid.UUID, eligible []uuid.UUID, chosen map[uuid.UUID]uuid.UUID) error {
	if *current != fateDecide {
		return nil
	}
	newOwner, decided := chosen[id]
	if !decided {
		return domain.ErrOwnershipPending
	}
	delete(chosen, id)
	if newOwner == uuid.Nil {
		*current = fateDelete
		return nil
	}
	if !slices.Contains(eligible, newOwner) {
		return domain.ErrOwnershipPending
	}
	*current, *owner = fatePass, newOwner
	return nil
}
