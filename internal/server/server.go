package server

import (
	"context"
	"errors"
	"fmt"
	"github.com/pitaya-md/sync/internal/job"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/pitaya-md/sync/internal/platform/revocation"
	"golang.org/x/time/rate"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/account"
	"github.com/pitaya-md/sync/internal/accountpage"
	"github.com/pitaya-md/sync/internal/agent"
	"github.com/pitaya-md/sync/internal/auth"
	"github.com/pitaya-md/sync/internal/deletion"
	"github.com/pitaya-md/sync/internal/device"
	"github.com/pitaya-md/sync/internal/devops"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/file"
	"github.com/pitaya-md/sync/internal/platform/authz"
	"github.com/pitaya-md/sync/internal/platform/avatar"
	"github.com/pitaya-md/sync/internal/platform/bus"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/feature"
	"github.com/pitaya-md/sync/internal/platform/lifecycle"
	"github.com/pitaya-md/sync/internal/platform/mail"
	"github.com/pitaya-md/sync/internal/platform/pages"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/pitaya-md/sync/internal/platform/s3"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/pitaya-md/sync/internal/profile"
	"github.com/pitaya-md/sync/internal/realtime"
	"github.com/pitaya-md/sync/internal/share"
	"github.com/pitaya-md/sync/internal/subscription"
	"github.com/pitaya-md/sync/internal/team"
	"github.com/pitaya-md/sync/internal/template"
	"github.com/pitaya-md/sync/internal/vault"
	"github.com/rs/zerolog/log"
)

var Version = "dev"

type Infra struct {
	Pool   *pgxpool.Pool
	Repos  Repositories
	Bus    bus.Bus
	PGBus  *postgres.SignalBus
	Mailer Mailer
	Stripe subscription.Gateway
}

type Server struct {
	cfg       *config.Config
	features  feature.Set
	infra     Infra
	lifecycle *lifecycle.Lifecycle
	handler   http.Handler
	events    *realtime.EventBroker
	listener  *postgres.Listener
	shares    *share.Service
	templates *template.Service
	janitor   *job.BlobJanitor
	mail      *job.MailDispatcher
}

func New(ctx context.Context, cfg *config.Config, infra Infra) *Server {
	features := feature.FromConfig(cfg)
	repos := infra.Repos
	life := lifecycle.New()
	guards := newProtection(cfg)

	var janitor *job.BlobJanitor
	if repos.BlobQueue != nil {
		janitor = job.NewBlobJanitor(repos.Tx, repos.BlobQueue, repos.Blobs, cfg.Jobs.SweepInterval)
		repos.BlobQueue = kickingBlobQueue{BlobQueue: repos.BlobQueue, kick: janitor.Kick}
	}

	var outbox EmailOutboxRepository
	var dispatcher *job.MailDispatcher
	if features.Mail && infra.Mailer != nil && repos.Outbox != nil {
		dispatcher = job.NewMailDispatcher(repos.Outbox, infra.Mailer)
		outbox = kickingOutbox{EmailOutboxRepository: repos.Outbox, kick: dispatcher.Kick}
	}
	var devOps devops.Notifier = devops.NewNoopNotifier()
	if cfg.DevOps.DiscordWebhookURL != "" {
		devOps = devops.NewAsyncNotifier(ctx, devops.NewDiscordNotifier(
			cfg.DevOps.DiscordWebhookURL, cfg.DevOps.DiscordUsername, cfg.DevOps.DiscordTimeout, cfg.Server.Environment,
		), 64)
	}

	hasher := auth.NewBcryptHasher().WithConcurrency(cfg.Protection.MaxConcurrentPasswordHashes)
	tokens := auth.NewJWTGenerator(cfg.Auth.AccessTokenSecret, cfg.Auth.AccessTokenExpiry, cfg.Auth.Issuer)
	revoked := revocation.New(cfg.Auth.AccessTokenExpiry, infra.Bus)
	authorizer := authz.NewCached(repos.Members).WithGuestPolicy(func(ctx context.Context, vaultID uuid.UUID) (bool, error) {
		if !features.Guests {
			return false, nil
		}
		v, err := repos.Vaults.GetByID(ctx, vaultID)
		if err != nil {
			return false, err
		}
		return v.AllowGuests, nil
	})
	infra.Bus.Subscribe(bus.KindAccessChanged, func(signal bus.Signal) {
		authorizer.Invalidate(signal.VaultID, signal.UserID)
	})
	infra.Bus.Subscribe(bus.KindVaultAccessChanged, func(signal bus.Signal) {
		authorizer.InvalidateVault(signal.VaultID)
	})

	agentService := agent.NewService(agent.Deps{
		Access: repos.Agents, Changes: repos.AgentChanges, Devices: repos.Devices, Members: repos.Members, Vaults: repos.Vaults, Authz: authorizer,
		Tx: repos.Tx, Tokens: tokens, Revoker: revoked, Enabled: features.Agents, VaultKey: cfg.VaultKey,
	})
	throttle := auth.NewLoginThrottle(cfg.Protection.LoginFailuresBeforeLockout)
	accounts := account.NewService(account.Deps{
		Guard:         throttle,
		Revoker:       revoked,
		Users:         repos.Users,
		Members:       repos.Members,
		VaultKeys:     repos.Keys,
		Bus:           infra.Bus,
		Tokens:        repos.UserTokens,
		RefreshTokens: repos.RefreshTokens,
		Outbox:        outbox,
		Hasher:        hasher,
		Blobs:         repos.Blobs,
		BlobQueue:     repos.BlobQueue,
		Avatars:       avatar.NewProcessor(cfg.Avatar.MaxBytes, cfg.Avatar.Size),
		Tx:            repos.Tx,
		PublicURL:     cfg.Server.PublicURL,
		Verification:  features.EmailVerification,
		ResetCodeKey:  derivedKey(cfg.Auth.AccessTokenSecret, "pitaya-reset-code"),
		OnPasswordSet: func(ctx context.Context, userID uuid.UUID, keptPageSession string) error {
			if err := repos.AuthCodes.DeleteByUser(ctx, userID); err != nil {
				return err
			}
			if err := repos.AccountPages.DeleteByUserExcept(ctx, userID, keptPageSession); err != nil {
				return err
			}
			return agentService.RevokeForUser(ctx, userID)
		},
	})

	var plans *subscription.PlanBook
	var entitlementChecker *subscription.EntitlementChecker
	if features.Subscription {
		entitlementChecker = subscription.NewEntitlementChecker(repos.Subscriptions, cfg.Subscription.CacheTTL)
		plans = subscription.NewPlanBook(entitlementChecker, subscription.PlanLimits{
			StorageBytes: cfg.Subscription.FreeStorage,
			Vaults:       cfg.Subscription.FreeVaults,
			Devices:      cfg.Subscription.FreeDevices,
		}, subscription.PlanLimits{
			StorageBytes: cfg.Subscription.DragonStorage,
			Vaults:       cfg.Subscription.DragonVaults,
			Devices:      cfg.Subscription.DragonDevices,
		})
	}
	authService := auth.NewService(auth.Deps{
		Users:            repos.Users,
		Tx:               repos.Tx,
		Devices:          repos.Devices,
		RefreshTokens:    repos.RefreshTokens,
		AuthCodes:        repos.AuthCodes,
		PageSessions:     repos.AccountPages,
		Hasher:           hasher,
		Tokens:           tokens,
		RefreshExpiry:    cfg.Auth.RefreshTokenExpiry,
		RegistrationMode: cfg.Auth.RegistrationMode,
		PreloginSecret:   derivedKey(cfg.Auth.AccessTokenSecret, "pitaya-prelogin-salt"),
		Registration: auth.RegistrationCodes{
			Required: features.EmailVerification, Codes: repos.SignUpCodes, Mailer: infra.Mailer,
			Key: derivedKey(cfg.Auth.AccessTokenSecret, "pitaya-registration-code"), PublicURL: cfg.Server.PublicURL,
		},
		DevOps:      devOps,
		Throttle:    throttle,
		Revoker:     revoked,
		MaxDevices:  cfg.Tenancy.MaxDevicesPerUser,
		DeviceLimit: planDeviceLimit(plans, cfg.Tenancy.MaxDevicesPerUser),
	})
	devices := device.NewService(device.Deps{Devices: repos.Devices, RefreshTokens: repos.RefreshTokens, PageSessions: repos.AccountPages, Revoker: revoked})

	teams := team.NewService(team.Deps{
		Teams: repos.Teams, Users: repos.Users, Vaults: repos.Vaults, Members: repos.Members, Keys: repos.Keys,
		Access: repos.Access, Tx: repos.Tx, Outbox: outbox, Bus: infra.Bus, Authz: authorizer,
		PublicURL: cfg.Server.PublicURL, GuestsEnabled: features.Guests, OnMemberLost: agentService.RevokeForMember,
		Images: avatar.NewProcessor(cfg.Avatar.MaxBytes, cfg.Avatar.Size), Blobs: repos.Blobs, BlobQueue: repos.BlobQueue,
		OwnerStorageLimit: planStorageLimit(plans), EmailTrust: inviteEmailTrust(features),
	})
	vaults := vault.NewService(vault.Deps{
		Vaults:          repos.Vaults,
		Members:         repos.Members,
		Keys:            repos.Keys,
		Files:           repos.Latest,
		Users:           repos.Users,
		Snapshots:       repos.Snapshots,
		Shares:          repos.Shares,
		BlobQueue:       repos.BlobQueue,
		Tx:              repos.Tx,
		Authz:           authorizer,
		CreationPolicy:  features.VaultCreation,
		QuotaManaged:    features.MultiTenant(),
		DefaultQuota:    cfg.Tenancy.DefaultVaultQuota,
		MaxOwnedVaults:  cfg.Tenancy.MaxVaultsPerUser,
		OwnedVaultLimit: planVaultLimit(plans, cfg.Tenancy.MaxVaultsPerUser),
		Bus:             infra.Bus,
		Teams:           teams,
		VaultKey:        cfg.VaultKey,
	})
	members := vault.NewMemberService(vault.MemberDeps{
		Members: repos.Members, Keys: repos.Keys, Vaults: repos.Vaults, Users: repos.Users, Access: repos.Access, Tx: repos.Tx, Bus: infra.Bus,
		Teams: teams, Authz: authorizer, GuestsEnabled: features.Guests, OnMemberLost: agentService.RevokeForMember,
	})
	accessRules := vault.NewAccessService(vault.AccessDeps{
		Access: repos.Access, Members: repos.Members, Tx: repos.Tx, Authz: authorizer, Bus: infra.Bus,
	})
	invites := vault.NewInviteService(vault.InviteDeps{
		Invites: repos.Invites, Members: repos.Members, Keys: repos.Keys, Users: repos.Users, Vaults: repos.Vaults,
		Access: repos.Access, Tx: repos.Tx, Outbox: outbox, Bus: infra.Bus, Authz: authorizer,
		PublicURL: cfg.Server.PublicURL, GuestsEnabled: features.Guests, MaxPending: cfg.Tenancy.MaxPendingInvites,
		EmailTrust: inviteEmailTrust(features), Teams: teams,
	})
	keys := vault.NewKeyService(vault.KeyDeps{Keys: repos.Keys, Members: repos.Members, Vaults: repos.Vaults, Users: repos.Users, Bus: infra.Bus, Authz: authorizer, VaultKey: cfg.VaultKey})

	events := realtime.NewEventBroker(64)
	accountEvents := realtime.NewEventBroker(64)
	var publisher file.EventPublisher
	if infra.PGBus == nil {
		publisher = events
	}
	shares := share.NewService(share.Deps{
		Shares:            repos.Shares,
		Vaults:            repos.Vaults,
		Files:             repos.Latest,
		Blobs:             repos.Blobs,
		BlobQueue:         repos.BlobQueue,
		Tx:                repos.Tx,
		Authz:             authorizer,
		MaxBytes:          cfg.Sync.MaxFileSize,
		MaxPerVault:       cfg.Tenancy.MaxSharesPerVault,
		EnforceQuota:      features.MultiTenant(),
		OwnerStorageLimit: planStorageLimit(plans),
	})
	templates := template.NewService(template.Deps{
		Templates: repos.Templates,
		Groups:    repos.Access,
		Users:     repos.Users,
		Vaults:    repos.Vaults,
		Tx:        repos.Tx,
		Authz:     authorizer,
	})
	files := file.NewService(file.Deps{
		Snapshots:  repos.Snapshots,
		Deltas:     repos.Deltas,
		Latest:     repos.Latest,
		Events:     repos.Events,
		Members:    repos.Members,
		Users:      repos.Users,
		Devices:    repos.Devices,
		Vaults:     repos.Vaults,
		Blobs:      repos.Blobs,
		BlobQueue:  repos.BlobQueue,
		Tx:         repos.Tx,
		Authz:      authorizer,
		Publisher:  publisher,
		CollabDocs: repos.CollabDocs,
		Shares:     shares,
		Access:     accessRules,
		DeltaPolicy: &file.DeltaPolicy{
			MaxDeltasBeforeSnapshot: cfg.Sync.MaxDeltasBeforeSnapshot,
			MaxDeltaSizeRatio:       cfg.Sync.MaxDeltaSizeRatio,
		},
		MaxFileSize:         cfg.Sync.MaxFileSize,
		MaxDeltaBytes:       cfg.Protection.MaxDeltaBytes,
		MaxSnapshotsPerFile: cfg.Sync.MaxSnapshotsPerFile,
		EnforceQuota:        features.MultiTenant(),
		OwnerStorageLimit:   planStorageLimit(plans),
	})

	infra.Bus.Subscribe(bus.KindSSE, func(signal bus.Signal) {
		events.Publish(signal.VaultID, realtime.Event{EventType: signal.Event, Data: string(signal.Data)})
	})
	infra.Bus.Subscribe(bus.KindAccount, func(signal bus.Signal) {
		for _, userID := range signal.Users {
			accountEvents.Publish(userID, realtime.Event{EventType: signal.Event, Data: string(signal.Data)})
		}
	})
	infra.Bus.Subscribe(bus.KindAccessChanged, func(signal bus.Signal) {
		events.DisconnectUser(signal.VaultID, signal.UserID)
	})
	infra.Bus.Subscribe(bus.KindVaultAccessChanged, func(signal bus.Signal) {
		events.Publish(signal.VaultID, realtime.Event{EventType: bus.VaultEventAccessChanged, Data: "{}"})
	})

	var subscriptionService *subscription.Service
	var subscriptionHandler *subscription.Handler
	if features.Subscription {
		gateway := infra.Stripe
		if gateway == nil {
			gateway = subscription.NewClient(cfg.Subscription.StripeSecretKey, cfg.Subscription.StripePriceID)
		}
		subscriptionService = subscription.NewService(subscription.Deps{
			Subscriptions: repos.Subscriptions,
			Gateway:       gateway,
			Users:         repos.Users,
			PlanProduct:   cfg.Subscription.StripePriceID,
			SiteURL:       domain.SiteURL(cfg.Server.SiteURL),
			RenewalGrace:  cfg.Subscription.RenewalGrace,
			DevOps:        devOps,
			Tx:            repos.Tx,
		})
		subscriptionHandler = subscription.NewHandler(subscriptionService, subscription.WebhookSecurity{StripeWebhookSecret: cfg.Subscription.StripeWebhookSecret}, entitlementChecker, plans, newUsageReader(plans, repos.Vaults, repos.Teams, repos.Devices, cfg.Tenancy.MaxVaultsPerUser, cfg.Tenancy.MaxDevicesPerUser))
	}

	deletionDeps := deletion.Deps{
		Accounts: repos.Accounts, Users: repos.Users, Vaults: repos.Vaults, Members: repos.Members, Keys: repos.Keys, Access: repos.Access,
		Teams: repos.Teams, Snapshots: repos.Snapshots, Shares: repos.Shares, Blobs: repos.BlobQueue, Tx: repos.Tx,
		Bus: infra.Bus, Authz: authorizer, Revoker: revoked,
		VerifyPassword: accounts.VerifyPassword, RemoveShares: shares.RemoveByCreator, RevokeAgents: agentService.RevokeForUser,
	}
	if outbox != nil {
		deletionDeps.Outbox = outbox
	}
	if subscriptionService != nil {
		deletionDeps.CloseBilling = subscriptionService.CloseAccount
		deletionDeps.HasPlan = subscriptionService.HasPlan
	}

	var collab *realtime.CollabHandler
	var presence CollabPresenceRepository
	if features.Collab {
		presence = repos.Presence
		collab = realtime.NewCollabHandler(realtime.CollabDeps{
			Broker:        realtime.NewRoomBroker(cfg.Collab.MaxPeersPerRoom, cfg.Collab.MaxBufBytes),
			Documents:     repos.CollabDocs,
			Presence:      repos.Presence,
			Members:       repos.Members,
			Users:         repos.Users,
			Bus:           infra.Bus,
			Tickets:       realtime.NewTicketSigner(cfg.Auth.AccessTokenSecret, time.Minute),
			Lifecycle:     life,
			FlushInterval: cfg.Collab.FlushInterval,
			Authz:         authorizer,
			Guard:         nil,
			Connections:   connectionLimiter(guards.collabSockets),
			MessageRate:   rate.Limit(cfg.Protection.CollabMessagesPerSecond),
			MessageBurst:  cfg.Protection.CollabMessagesBurst,
		})
	}

	s := &Server{cfg: cfg, features: features, infra: infra, lifecycle: life, events: events, shares: shares, templates: templates, janitor: janitor, mail: dispatcher}
	registration := feature.RegistrationStatus(features, repos.Users.HasAny)
	s.handler = newRouter(cfg, features, routes{
		auth:    auth.NewHandler(authService),
		account: account.NewHandler(accounts),
		accountPage: accountpage.NewHandler(accountpage.HandlerDeps{
			Service: accountpage.NewService(accountpage.Deps{
				Credentials: authService, Sessions: repos.AccountPages, Users: repos.Users, Tx: repos.Tx,
			}),
			PublicURL:  cfg.Server.PublicURL,
			SiteURL:    domain.SiteURL(cfg.Server.SiteURL),
			WriteError: auth.WriteError,
			Page: pages.Account{
				Host: hostOf(cfg.Server.PublicURL), Avatars: features.Avatars, Verification: features.EmailVerification, PasswordReset: features.PasswordReset,
				Plan: features.Subscription, AvatarMaxBytes: cfg.Avatar.MaxBytes,
			},
			Registration: registration,
		}),
		profile: profile.NewHandler(profile.NewService(profile.Deps{
			Profiles: repos.Profiles, Blobs: repos.Blobs, StateKey: derivedKey(cfg.Auth.AccessTokenSecret, "pitaya-github-state"),
			GitHub: profile.NewGitHubClient(profile.GitHubApp{
				ClientID: cfg.GitHub.ClientID, ClientSecret: cfg.GitHub.ClientSecret, URL: cfg.GitHub.URL, APIURL: cfg.GitHub.APIURL,
				ReturnURL: cfg.Server.SiteURL + "/account/github",
			}),
		}), features.Avatars),
		deletion:     deletion.NewHandler(deletion.NewService(deletionDeps)),
		device:       device.NewHandler(devices),
		vault:        vault.NewHandler(vaults),
		member:       vault.NewMemberHandler(members),
		access:       vault.NewAccessHandler(accessRules),
		invite:       vault.NewInviteHandler(invites),
		key:          vault.NewKeyHandler(keys),
		team:         team.NewHandler(teams, cfg.Server.PublicURL),
		file:         file.NewHandler(files),
		share:        share.NewHandler(shares, cfg.Server.PublicURL),
		template:     template.NewHandler(templates),
		sse:          realtime.NewSSEHandler(realtime.SSEDeps{Broker: events, Events: repos.Events, Members: repos.Members, Authz: authorizer, Lifecycle: life, Revoked: revoked.Revoked}),
		accountSSE:   realtime.NewAccountSSEHandler(realtime.AccountSSEDeps{Broker: accountEvents, Lifecycle: life, Revoked: revoked.Revoked}),
		collab:       collab,
		readiness:    NewReadinessHandler(infra.Pool, repos.Blobs, life),
		subscription: subscriptionHandler,
		agent:        agent.NewHandler(agentService),
		agentGate:    newAgentGate(agentService, features.Agents),
		tokens:       revocation.NewValidator(tokens, revoked),
		protection:   guards,
		overview: &OverviewHandler{
			accounts:      accounts,
			devices:       devices,
			vaults:        vaults,
			members:       members,
			invites:       invites,
			access:        accessRules,
			subscriptions: subscriptionService,
			plans:         plans,
			usage:         newUsageReader(plans, repos.Vaults, repos.Teams, repos.Devices, cfg.Tenancy.MaxVaultsPerUser, cfg.Tenancy.MaxDevicesPerUser),
			authz:         authorizer,
			deviceStore:   repos.Devices,
			memberStore:   repos.Members,
			presence:      presence,
		},
		hasAnyAccount: repos.Users.HasAny,
		signIn: auth.NewSignInPage(auth.SignInPageDeps{
			Host: hostOf(cfg.Server.PublicURL), PasswordReset: features.PasswordReset, EmailCode: features.EmailVerification,
			Registration: registration,
		}),
	})

	if infra.Pool != nil && infra.PGBus != nil {
		s.listener = postgres.NewListener(infra.Pool)
		relay := postgres.NewSyncEventRelay(repos.Events, events.PublishSyncEvent)
		s.listener.Handle("sync_events", relay.Handler())
		s.listener.OnReconnect(relay.CatchUp)
		s.listener.OnReconnect(func(ctx context.Context) {
			authorizer.InvalidateAll()
			for _, vaultID := range events.Topics() {
				infra.PGBus.Dispatch(bus.Signal{Kind: bus.KindVaultAccessChanged, VaultID: vaultID})
			}
			for _, userID := range accountEvents.Topics() {
				accountEvents.Publish(userID, realtime.Event{EventType: "reset", Data: `{"reason":"events_missed"}`})
			}
		})
		s.listener.Handle(postgres.SignalChannel, infra.PGBus.Handler())
		if entitlementChecker != nil {
			s.listener.Handle("subscription_updates", postgres.SubscriptionInvalidationHandler(entitlementChecker.Invalidate))
		}
	}
	return s
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) Start(ctx context.Context) {
	if s.listener != nil {
		go s.listener.Run(ctx)
	}
	startBackgroundJobs(ctx, s.cfg, s.features, s.infra, s.shares, s.templates, s.janitor, s.mail)
}

func (s *Server) Shutdown(srv *http.Server) {
	log.Info().Msg("draining server")
	telemetry.SetReady(false)
	s.lifecycle.StartDrain()
	time.Sleep(s.cfg.Server.DrainDelay)

	if !s.lifecycle.CloseStreams(s.cfg.Server.ShutdownTimeout) {
		log.Warn().Msg("realtime streams did not close before timeout")
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Error().Err(err).Msg("server forced to shutdown")
	}
}

func NewInfra(ctx context.Context, cfg *config.Config) (Infra, func(), error) {
	mailer, err := newMailer(cfg)
	if err != nil {
		return Infra{}, nil, err
	}
	if cfg.UseFakeRepos {
		log.Info().Msg("using in-memory fake repositories")
		return Infra{Repos: FakeRepositories(), Bus: bus.NewMemory(), Mailer: mailer}, func() {}, nil
	}

	pool, err := postgres.NewPool(ctx, cfg.Database)
	if err != nil {
		return Infra{}, nil, fmt.Errorf("connecting to database: %w", err)
	}
	blobs, err := s3.NewBlobStorage(ctx, cfg.S3)
	if err != nil {
		pool.Close()
		return Infra{}, nil, fmt.Errorf("connecting to object storage: %w", err)
	}
	repos := PostgresRepositories(pool, blobs)
	if cfg.Bus == config.BusMemory {
		repos.Presence = fake.NewCollabPresenceRepository()
		return Infra{Pool: pool, Repos: repos, Bus: bus.NewMemory(), Mailer: mailer}, pool.Close, nil
	}
	pgBus := postgres.NewSignalBus(pool)
	return Infra{
		Pool:   pool,
		Repos:  repos,
		Bus:    pgBus,
		PGBus:  pgBus,
		Mailer: mailer,
	}, pool.Close, nil
}

func newMailer(cfg *config.Config) (Mailer, error) {
	switch cfg.Mail.Driver {
	case "none":
		log.Info().Msg("mail disabled")
		return nil, nil
	case "log":
		renderer, err := mail.NewRenderer()
		if err != nil {
			return nil, err
		}
		renderer = renderer.WithPublicURL(cfg.Server.PublicURL)
		log.Info().Msg("mail driver: log")
		return mail.NewLogMailer(renderer), nil
	case "resend":
		renderer, err := mail.NewRenderer()
		if err != nil {
			return nil, err
		}
		mailer, err := mail.NewResendMailer(mail.ResendConfig{
			APIKey:  cfg.Mail.ResendAPIKey,
			URL:     cfg.Mail.ResendURL,
			From:    cfg.Mail.From,
			Timeout: cfg.Mail.Timeout,
		}, renderer.WithPublicURL(cfg.Server.PublicURL))
		if err != nil {
			return nil, err
		}
		log.Info().Msg("mail driver: resend")
		return mailer, nil
	default:
		renderer, err := mail.NewRenderer()
		if err != nil {
			return nil, err
		}
		renderer = renderer.WithPublicURL(cfg.Server.PublicURL)
		mailer, err := mail.NewSMTPMailer(mail.SMTPConfig{
			Host:     cfg.Mail.Host,
			Port:     cfg.Mail.Port,
			Username: cfg.Mail.Username,
			Password: cfg.Mail.Password,
			From:     cfg.Mail.From,
			TLSMode:  cfg.Mail.TLSMode,
			Timeout:  cfg.Mail.Timeout,
		}, renderer)
		if err != nil {
			return nil, err
		}
		log.Info().Str("host", cfg.Mail.Host).Msg("mail driver: smtp")
		return mailer, nil
	}
}

func (s *Server) waitBackground() {
	if s.mail != nil {
		s.mail.Wait()
	}
}

func Run(cfg *config.Config) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	tel, err := telemetry.Start(ctx, telemetry.Options{
		ServiceVersion: Version,
		Environment:    cfg.Server.Environment,
		Deployment:     cfg.Deployment,
	})
	if err != nil {
		return fmt.Errorf("starting telemetry: %w", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := tel.Shutdown(shutdownCtx); err != nil {
			log.Error().Err(err).Msg("telemetry shutdown failed")
		}
	}()

	if cfg.Database.MigrateOnStart && !cfg.UseFakeRepos {
		log.Info().Msg("running migrations")
		if err := postgres.RunMigrationCommand(cfg.Database, []string{"up"}); err != nil {
			return fmt.Errorf("migrating database: %w", err)
		}
	}

	infra, closeInfra, err := NewInfra(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		stop()
		closeInfra()
	}()

	s := New(ctx, cfg, infra)
	s.Start(ctx)
	defer s.waitBackground()
	if infra.Pool != nil {
		go observePool(ctx, infra.Pool)
	}

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadTimeout:       cfg.Server.ReadTimeout,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info().Str("addr", addr).Str("version", Version).Msg("starting server")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-serveErr:
		return err
	case <-shutdown:
	}

	s.Shutdown(srv)
	stop()
	log.Info().Msg("server stopped")
	return nil
}

func observePool(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	record := func() {
		stat := pool.Stat()
		telemetry.SetPoolStats(int64(stat.AcquiredConns()), int64(stat.IdleConns()), int64(stat.MaxConns()))
	}
	record()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			record()
		}
	}
}

func hostOf(publicURL string) string {
	if parsed, err := url.Parse(publicURL); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return publicURL
}
