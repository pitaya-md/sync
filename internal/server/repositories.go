package server

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/agent"
	"github.com/pitaya-md/sync/internal/deletion"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/pitaya-md/sync/internal/profile"
)

type Repositories struct {
	Users         UserRepository
	Accounts      deletion.AccountRepository
	Devices       DeviceRepository
	RefreshTokens RefreshTokenRepository
	UserTokens    UserTokenRepository
	AuthCodes     AuthCodeRepository
	SignUpCodes   RegistrationCodeRepository
	AccountPages  AccountSessionRepository
	Profiles      profile.Repository
	Vaults        VaultRepository
	Members       VaultMemberRepository
	Access        VaultAccessRepository
	Invites       VaultInviteRepository
	Keys          VaultKeyRepository
	Teams         TeamRepository
	Snapshots     FileSnapshotRepository
	Deltas        FileDeltaRepository
	Latest        FileLatestRepository
	Events        SyncEventRepository
	CollabDocs    CollabDocumentRepository
	Presence      CollabPresenceRepository
	Subscriptions SubscriptionRepository
	Outbox        EmailOutboxRepository
	Shares        ShareRepository
	Templates     TemplateRepository
	Agents        AgentAccessRepository
	AgentChanges  agent.ChangeRepository
	Blobs         BlobStorage
	BlobQueue     BlobQueue
	Tx            Transactor
	Locker        Locker
}

func FakeRepositories() Repositories {
	users := fake.NewUserRepository()
	devices := fake.NewDeviceRepository()
	refreshTokens := fake.NewRefreshTokenRepository()
	vaults := fake.NewVaultRepository()
	members := fake.NewVaultMemberRepository()
	invites := fake.NewVaultInviteRepository()
	keys := fake.NewVaultKeyRepository()
	teams := fake.NewTeamRepository()
	teams.ResolveDetailsWith(vaults, users)
	snapshots := fake.NewFileSnapshotRepository()
	vaults.ResolveSummariesWith(members, keys)
	vaults.ResolveTeamStorage(teams)
	invites.ResolveDetailsWith(vaults, users)
	snapshots.ResolveAuthorsWith(users, devices)
	latest := fake.NewFileLatestRepository()
	deltas := fake.NewFileDeltaRepository()
	collabDocs := fake.NewCollabDocumentRepository()
	snapshots.ResolveHistoryWith(latest, deltas, collabDocs)
	members.ResolveFilesWith(latest)
	templates := fake.NewTemplateRepository()
	templates.ResolveListingsWith(users, vaults)

	events := fake.NewSyncEventRepository()
	sessions := fake.NewAccountSessionRepository(users, devices, refreshTokens)
	profiles := fake.NewProfileRepository(users)

	return Repositories{
		Users:         users,
		Accounts:      fake.NewErasureRepository(users, sessions, refreshTokens, profiles, keys),
		Devices:       devices,
		RefreshTokens: refreshTokens,
		UserTokens:    fake.NewUserTokenRepository(),
		AuthCodes:     fake.NewAuthCodeRepository(users),
		SignUpCodes:   fake.NewRegistrationCodeRepository(),
		AccountPages:  sessions,
		Profiles:      profiles,
		Vaults:        vaults,
		Members:       members,
		Access:        members,
		Invites:       invites,
		Keys:          keys,
		Teams:         teams,
		Snapshots:     snapshots,
		Deltas:        deltas,
		Latest:        latest,
		Events:        events,
		CollabDocs:    collabDocs,
		Presence:      fake.NewCollabPresenceRepository(),
		Subscriptions: fake.NewSubscriptionRepository(),
		Outbox:        fake.NewEmailOutboxRepository(),
		Shares:        fake.NewShareRepository(),
		Templates:     templates,
		Agents:        fake.NewAgentAccessRepository(),
		AgentChanges:  fake.NewAgentChangeRepository(latest, snapshots, events),
		Blobs:         fake.NewBlobStorage(),
		BlobQueue:     fake.NewBlobQueue(),
		Tx:            fake.NewTransactor(),
		Locker:        fake.NewLocker(),
	}
}

func PostgresRepositories(pool *pgxpool.Pool, blobs BlobStorage) Repositories {
	return Repositories{
		Users:         postgres.NewUserRepository(pool),
		Accounts:      postgres.NewErasureRepository(pool),
		Devices:       postgres.NewDeviceRepository(pool),
		RefreshTokens: postgres.NewRefreshTokenRepository(pool),
		UserTokens:    postgres.NewUserTokenRepository(pool),
		AuthCodes:     postgres.NewAuthCodeRepository(pool),
		SignUpCodes:   postgres.NewRegistrationCodeRepository(pool),
		AccountPages:  postgres.NewAccountSessionRepository(pool),
		Profiles:      postgres.NewProfileRepository(pool),
		Vaults:        postgres.NewVaultRepository(pool),
		Members:       postgres.NewVaultMemberRepository(pool),
		Access:        postgres.NewVaultAccessRepository(pool),
		Invites:       postgres.NewVaultInviteRepository(pool),
		Keys:          postgres.NewVaultKeyRepository(pool),
		Teams:         postgres.NewTeamRepository(pool),
		Snapshots:     postgres.NewFileSnapshotRepository(pool),
		Deltas:        postgres.NewFileDeltaRepository(pool),
		Latest:        postgres.NewFileLatestRepository(pool),
		Events:        postgres.NewSyncEventRepository(pool),
		CollabDocs:    postgres.NewCollabDocumentRepository(pool),
		Presence:      postgres.NewCollabPresenceRepository(pool),
		Subscriptions: postgres.NewSubscriptionRepository(pool),
		Outbox:        postgres.NewEmailOutboxRepository(pool),
		Shares:        postgres.NewShareRepository(pool),
		Templates:     postgres.NewTemplateRepository(pool),
		Agents:        postgres.NewAgentAccessRepository(pool),
		AgentChanges:  postgres.NewAgentChangeRepository(pool),
		Blobs:         blobs,
		BlobQueue:     postgres.NewBlobQueue(pool),
		Tx:            postgres.NewTransactor(pool),
		Locker:        postgres.NewLocker(pool),
	}
}
