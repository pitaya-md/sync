package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/authz"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/pitaya-md/sync/internal/platform/txhook"
	"github.com/pitaya-md/sync/internal/platform/vaultkey"
	"github.com/rs/zerolog/log"
)

const (
	maxNameRunes   = 64
	maxFolders     = 50
	maxActive      = 10
	tokenTTL       = 900
	deviceTokenLen = 32
)

type Service struct {
	access   AccessRepository
	changes  ChangeRepository
	devices  DeviceRepository
	members  MemberRepository
	vaults   VaultRepository
	authz    *authz.Authorizer
	tx       Transactor
	tokens   TokenIssuer
	revoker  Revoker
	enabled  bool
	vaultKey []byte
}

type Deps struct {
	Access   AccessRepository
	Changes  ChangeRepository
	Devices  DeviceRepository
	Members  MemberRepository
	Vaults   VaultRepository
	Authz    *authz.Authorizer
	Tx       Transactor
	Tokens   TokenIssuer
	Revoker  Revoker
	Enabled  bool
	VaultKey []byte
}

func NewService(d Deps) *Service {
	return &Service{access: d.Access, changes: d.Changes, devices: d.Devices, members: d.Members, vaults: d.Vaults, authz: d.Authz, tx: d.Tx, tokens: d.Tokens, revoker: d.Revoker, enabled: d.Enabled, vaultKey: d.VaultKey}
}

type CreateInput struct {
	ID                uuid.UUID
	VaultID           uuid.UUID
	UserID            uuid.UUID
	Name              string
	Mode              domain.AgentMode
	AllFolders        bool
	Folders           []string
	MemoryFolder      string
	AuthHash          []byte
	PublicKey         []byte
	EncryptedVaultKey []byte
}

type TokenResult struct {
	AccessToken       string
	ExpiresIn         int
	VaultID           uuid.UUID
	Mode              domain.AgentMode
	AllFolders        bool
	Folders           []string
	MemoryFolder      string
	EncryptedVaultKey []byte
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*domain.AgentAccess, bool, error) {
	if err := validateCreate(input); err != nil {
		return nil, false, err
	}
	scope, err := s.creatorScope(ctx, input.VaultID, input.UserID)
	if err != nil {
		return nil, false, err
	}
	if !coversNotes(scope, input.Mode, input.AllFolders, input.Folders) || !coversFolder(scope, input.MemoryFolder, true) {
		return nil, false, domain.ErrInsufficientRole
	}
	managed, err := s.managedVault(ctx, input.VaultID)
	if err != nil {
		return nil, false, err
	}
	if managed && len(input.EncryptedVaultKey) > 0 {
		return nil, false, domain.ErrInvalidInput
	}
	if !managed && len(input.EncryptedVaultKey) == 0 {
		return nil, false, domain.ErrInvalidInput
	}

	existing, err := s.access.GetByID(ctx, input.ID)
	if err == nil {
		if existing.CreatedBy != input.UserID || !sameAccess(existing, input) {
			return nil, false, domain.ErrAlreadyExists
		}
		return existing, false, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return nil, false, err
	}
	count, err := s.access.CountByVaultUser(ctx, input.VaultID, input.UserID)
	if err != nil {
		return nil, false, err
	}
	if count >= maxActive {
		return nil, false, domain.ErrLimitReached
	}

	now := time.Now().UTC()
	created := &domain.AgentAccess{
		ID:                input.ID,
		VaultID:           input.VaultID,
		CreatedBy:         input.UserID,
		Name:              strings.TrimSpace(input.Name),
		Mode:              input.Mode,
		AllFolders:        input.AllFolders,
		Folders:           append([]string{}, input.Folders...),
		MemoryFolder:      input.MemoryFolder,
		AuthHash:          append([]byte(nil), input.AuthHash...),
		PublicKey:         append([]byte(nil), input.PublicKey...),
		EncryptedVaultKey: append([]byte{}, input.EncryptedVaultKey...),
		CreatedAt:         now,
	}
	token := make([]byte, deviceTokenLen)
	if _, err := rand.Read(token); err != nil {
		return nil, false, err
	}
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.devices.Create(ctx, &domain.Device{
			ID:          created.ID,
			UserID:      created.CreatedBy,
			DeviceName:  created.Name,
			DeviceType:  "agent",
			DeviceToken: base64.RawURLEncoding.EncodeToString(token),
			LastSeenAt:  now,
			CreatedAt:   now,
			IsAgent:     true,
		}); err != nil {
			return err
		}
		return s.access.Create(ctx, created)
	})
	if errors.Is(err, domain.ErrAlreadyExists) {
		return nil, false, domain.ErrAlreadyExists
	}
	if err != nil {
		return nil, false, err
	}
	return created, true, nil
}

type UpdateInput struct {
	ID           uuid.UUID
	VaultID      uuid.UUID
	UserID       uuid.UUID
	Name         *string
	Mode         *domain.AgentMode
	AllFolders   *bool
	Folders      *[]string
	MemoryFolder *string
}

func (s *Service) Update(ctx context.Context, input UpdateInput) (*domain.AgentAccess, error) {
	if (input.AllFolders == nil) != (input.Folders == nil) {
		return nil, domain.ErrInvalidInput
	}
	scope, err := s.creatorScope(ctx, input.VaultID, input.UserID)
	if err != nil {
		return nil, err
	}
	var updated *domain.AgentAccess
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		current, err := s.access.GetForUpdate(ctx, input.ID)
		if err != nil {
			return err
		}
		if current.VaultID != input.VaultID || current.CreatedBy != input.UserID {
			return domain.ErrNotFound
		}
		next := *current
		if err := applyUpdate(&next, input); err != nil {
			return err
		}
		if widensNotes(*current, next) && !coversNotes(scope, next.Mode, next.AllFolders, next.Folders) {
			return domain.ErrInsufficientRole
		}
		if next.MemoryFolder != current.MemoryFolder && !coversFolder(scope, next.MemoryFolder, true) {
			return domain.ErrInsufficientRole
		}
		updated = &next
		if sameReach(*current, next) && current.Name == next.Name {
			return nil
		}
		now := time.Now().UTC()
		next.ChangedAt = &now
		if err := s.access.Update(ctx, &next); err != nil {
			return err
		}
		txhook.AfterCommit(ctx, func() {
			telemetry.AttachTrace(ctx, log.Info()).
				Str("agent_id", next.ID.String()).
				Str("vault_id", next.VaultID.String()).
				Str("mode_before", string(current.Mode)).
				Str("mode_after", string(next.Mode)).
				Bool("all_folders_before", current.AllFolders).
				Bool("all_folders_after", next.AllFolders).
				Int("folders_before", len(current.Folders)).
				Int("folders_after", len(next.Folders)).
				Msg("agent access changed")
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func applyUpdate(access *domain.AgentAccess, input UpdateInput) error {
	if input.Name != nil {
		if !validName(*input.Name) {
			return domain.ErrInvalidInput
		}
		access.Name = strings.TrimSpace(*input.Name)
	}
	if input.Mode != nil {
		if !input.Mode.Valid() {
			return domain.ErrInvalidInput
		}
		access.Mode = *input.Mode
	}
	if input.Folders != nil {
		if !validFolders(*input.AllFolders, *input.Folders) {
			return domain.ErrInvalidInput
		}
		access.AllFolders = *input.AllFolders
		access.Folders = append([]string{}, *input.Folders...)
	}
	if input.MemoryFolder != nil {
		if !validFolder(*input.MemoryFolder) {
			return domain.ErrInvalidInput
		}
		access.MemoryFolder = *input.MemoryFolder
	}
	return nil
}

func widensNotes(current, next domain.AgentAccess) bool {
	if next.Mode == domain.AgentModeEdit && current.Mode != domain.AgentModeEdit {
		return true
	}
	if current.AllFolders {
		return false
	}
	if next.AllFolders {
		return true
	}
	return slices.ContainsFunc(next.Folders, func(folder string) bool { return !slices.Contains(current.Folders, folder) })
}

func sameReach(a, b domain.AgentAccess) bool {
	return a.Mode == b.Mode && a.AllFolders == b.AllFolders && a.MemoryFolder == b.MemoryFolder && slices.Equal(a.Folders, b.Folders)
}

func (s *Service) creatorScope(ctx context.Context, vaultID, userID uuid.UUID) (domain.Scope, error) {
	member, err := s.members.GetByVaultAndUser(ctx, vaultID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Scope{}, domain.ErrVaultAccessDenied
		}
		return domain.Scope{}, err
	}
	if member.Role == domain.VaultRoleGuest {
		return domain.Scope{}, domain.ErrInsufficientRole
	}
	access, err := s.authz.Access(ctx, vaultID, userID, domain.PermFileRead)
	if err != nil {
		return domain.Scope{}, err
	}
	return access.Scope, nil
}

func (s *Service) List(ctx context.Context, vaultID, userID uuid.UUID) ([]domain.AgentAccess, error) {
	member, err := s.members.GetByVaultAndUser(ctx, vaultID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrVaultAccessDenied
		}
		return nil, err
	}
	all, err := s.access.ListByVault(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.AgentAccess, 0, len(all))
	for _, access := range all {
		if access.CreatedBy == userID || domain.HasFullAccess(member.Role) {
			out = append(out, access)
		}
	}
	return out, nil
}

func (s *Service) Revoke(ctx context.Context, vaultID, userID, accessID uuid.UUID) error {
	member, err := s.members.GetByVaultAndUser(ctx, vaultID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrVaultAccessDenied
		}
		return err
	}
	access, err := s.access.GetByID(ctx, accessID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			device, deviceErr := s.devices.GetByID(ctx, accessID)
			if deviceErr == nil && device.IsAgent && device.UserID == userID {
				return nil
			}
			return domain.ErrNotFound
		}
		return err
	}
	if access.VaultID != vaultID {
		return domain.ErrNotFound
	}
	if access.CreatedBy != userID && !domain.HasFullAccess(member.Role) {
		return domain.ErrNotFound
	}
	return s.revokeIDs(ctx, []uuid.UUID{access.ID})
}

func (s *Service) Exchange(ctx context.Context, id uuid.UUID, auth []byte) (*TokenResult, error) {
	if !s.enabled {
		return nil, domain.ErrFeatureDisabled
	}
	sum := sha256.Sum256(auth)
	access, err := s.access.GetByID(ctx, id)
	if err != nil {
		subtle.ConstantTimeCompare(sum[:], make([]byte, sha256.Size))
		return nil, domain.ErrAgentAccessInvalid
	}
	if subtle.ConstantTimeCompare(sum[:], access.AuthHash) != 1 {
		return nil, domain.ErrAgentAccessInvalid
	}
	device, err := s.devices.GetByID(ctx, access.ID)
	if err != nil || device.Revoked || !device.IsAgent {
		return nil, domain.ErrAgentAccessInvalid
	}
	token, err := s.tokens.GenerateAgentToken(access.CreatedBy, access.ID)
	if err != nil {
		return nil, err
	}
	_ = s.access.Touch(ctx, access.ID)
	key := access.EncryptedVaultKey
	managed, err := s.managedVault(ctx, access.VaultID)
	if err != nil {
		return nil, err
	}
	if managed {
		opened, err := s.openManaged(ctx, access.VaultID)
		if err != nil {
			return nil, err
		}
		key = opened
	}
	return &TokenResult{
		AccessToken:       token,
		ExpiresIn:         tokenTTL,
		VaultID:           access.VaultID,
		Mode:              access.Mode,
		AllFolders:        access.AllFolders,
		Folders:           access.Folders,
		MemoryFolder:      access.MemoryFolder,
		EncryptedVaultKey: key,
	}, nil
}

func (s *Service) managedVault(ctx context.Context, vaultID uuid.UUID) (bool, error) {
	if s.vaults == nil {
		return false, nil
	}
	vault, err := s.vaults.GetByID(ctx, vaultID)
	if err != nil {
		return false, err
	}
	return vault.EncryptionMode == domain.EncryptionManaged, nil
}

func (s *Service) openManaged(ctx context.Context, vaultID uuid.UUID) ([]byte, error) {
	vault, err := s.vaults.GetByID(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	return vaultkey.Open(s.vaultKey, vault.ManagedKey)
}

func (s *Service) Lookup(ctx context.Context, id uuid.UUID) (*domain.AgentAccess, error) {
	if !s.enabled {
		return nil, domain.ErrFeatureDisabled
	}
	access, err := s.access.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	device, err := s.devices.GetByID(ctx, id)
	if err != nil || device.Revoked || !device.IsAgent {
		return nil, domain.ErrNotFound
	}
	return access, nil
}

func (s *Service) RevokeForMember(ctx context.Context, vaultID, userID uuid.UUID) error {
	ids, err := s.access.DeleteByVaultUser(ctx, vaultID, userID)
	if err != nil {
		return err
	}
	if err := s.revokeDevices(ctx, ids); err != nil {
		return err
	}
	s.publishRevoke(ctx, ids)
	return nil
}

func (s *Service) RevokeForUser(ctx context.Context, userID uuid.UUID) error {
	ids, err := s.access.DeleteByUser(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.revokeDevices(ctx, ids); err != nil {
		return err
	}
	s.publishRevoke(ctx, ids)
	return nil
}

func (s *Service) revokeDevices(ctx context.Context, ids []uuid.UUID) error {
	for _, id := range ids {
		if err := s.devices.Revoke(ctx, id); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
	}
	return nil
}

func (s *Service) revokeIDs(ctx context.Context, ids []uuid.UUID) error {
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		for _, id := range ids {
			if err := s.access.Delete(ctx, id); err != nil {
				return err
			}
			if err := s.devices.Revoke(ctx, id); err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.publishRevoke(ctx, ids)
	return nil
}

func (s *Service) publishRevoke(ctx context.Context, ids []uuid.UUID) {
	if s.revoker == nil {
		return
	}
	txhook.AfterCommit(ctx, func() {
		for _, id := range ids {
			s.revoker.RevokeDevice(context.WithoutCancel(ctx), id)
		}
	})
}

func validateCreate(input CreateInput) error {
	if input.ID == uuid.Nil || !validName(input.Name) || !input.Mode.Valid() {
		return domain.ErrInvalidInput
	}
	if !validFolder(input.MemoryFolder) || !validFolders(input.AllFolders, input.Folders) {
		return domain.ErrInvalidInput
	}
	if len(input.AuthHash) != sha256.Size || len(input.PublicKey) != 32 {
		return domain.ErrInvalidInput
	}
	return nil
}

func validFolder(folder string) bool {
	return strings.HasSuffix(folder, "/") && domain.IsNotePath(folder+"note.md")
}

func validFolders(allFolders bool, folders []string) bool {
	if len(folders) > maxFolders || (allFolders && len(folders) > 0) {
		return false
	}
	seen := map[string]bool{}
	for _, folder := range folders {
		if !validFolder(folder) || seen[folder] {
			return false
		}
		seen[folder] = true
	}
	return true
}

func validName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && utf8.RuneCountInString(name) <= maxNameRunes
}

func coversNotes(scope domain.Scope, mode domain.AgentMode, allFolders bool, folders []string) bool {
	writes := mode == domain.AgentModeEdit
	if allFolders {
		return scope.All || scope.Base >= domain.AccessEdit || (!writes && scope.Base >= domain.AccessView)
	}
	return !slices.ContainsFunc(folders, func(folder string) bool { return !coversFolder(scope, folder, writes) })
}

func coversFolder(scope domain.Scope, folder string, write bool) bool {
	allowed := scope.CanRead(folder)
	if write {
		allowed = scope.CanWrite(folder)
	}
	if !allowed {
		return false
	}
	for _, rule := range scope.Rules {
		if rule.Path == folder || strings.HasPrefix(rule.Path, folder) {
			if write && rule.Level < domain.AccessEdit {
				return false
			}
			if !write && rule.Level < domain.AccessView {
				return false
			}
		}
	}
	return true
}

func sameAccess(existing *domain.AgentAccess, input CreateInput) bool {
	if existing.VaultID != input.VaultID || existing.Name != strings.TrimSpace(input.Name) || existing.MemoryFolder != input.MemoryFolder {
		return false
	}
	if !bytes.Equal(existing.AuthHash, input.AuthHash) || !bytes.Equal(existing.PublicKey, input.PublicKey) || !bytes.Equal(existing.EncryptedVaultKey, input.EncryptedVaultKey) {
		return false
	}
	return existing.Mode == input.Mode && existing.AllFolders == input.AllFolders && slices.Equal(existing.Folders, input.Folders)
}
