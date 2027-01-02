package server

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/pitaya-md/sync/internal/account"
	"github.com/pitaya-md/sync/internal/accountpage"
	"github.com/pitaya-md/sync/internal/agent"
	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/auth"
	"github.com/pitaya-md/sync/internal/deletion"
	"github.com/pitaya-md/sync/internal/device"
	"github.com/pitaya-md/sync/internal/file"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/feature"
	"github.com/pitaya-md/sync/internal/platform/httpx"
	"github.com/pitaya-md/sync/internal/platform/middleware"
	"github.com/pitaya-md/sync/internal/platform/pages"
	"github.com/pitaya-md/sync/internal/profile"
	"github.com/pitaya-md/sync/internal/realtime"
	"github.com/pitaya-md/sync/internal/share"
	"github.com/pitaya-md/sync/internal/subscription"
	"github.com/pitaya-md/sync/internal/team"
	"github.com/pitaya-md/sync/internal/template"
	"github.com/pitaya-md/sync/internal/vault"
)

type routes struct {
	auth          *auth.Handler
	account       *account.Handler
	accountPage   *accountpage.Handler
	profile       *profile.Handler
	deletion      *deletion.Handler
	device        *device.Handler
	vault         *vault.Handler
	member        *vault.MemberHandler
	access        *vault.AccessHandler
	invite        *vault.InviteHandler
	key           *vault.KeyHandler
	team          *team.Handler
	file          *file.Handler
	share         *share.Handler
	template      *template.Handler
	sse           *realtime.SSEHandler
	accountSSE    *realtime.AccountSSEHandler
	collab        *realtime.CollabHandler
	readiness     *ReadinessHandler
	subscription  *subscription.Handler
	agent         *agent.Handler
	agentGate     *agentGate
	tokens        httpx.TokenValidator
	overview      *OverviewHandler
	protection    protection
	hasAnyAccount feature.AccountLookup
	signIn        *auth.SignInPage
}

const accountPagePath = "/account/web"

func newRouter(cfg *config.Config, features feature.Set, h routes) http.Handler {
	r := chi.NewRouter()
	guard := h.protection
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteErrorWithCode(w, http.StatusNotFound, "this server has no such address", "route_not_found")
	})

	r.Use(guard.clientIP)

	r.Use(forAccountPage(h.accountPage.SiteCORS(), cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORS.AllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Device-ID", "X-Device-Token", "X-Request-ID", "X-File-Path", "X-File-Path-Encoding", "X-Base-Version", "X-Local-Hash", "X-Checksum", "X-Content-Type", "Last-Event-ID", "If-None-Match"},
		ExposedHeaders:   []string{"X-Request-ID", "X-File-Path", "X-File-Path-Encoded", "X-File-Version", "X-Checksum", "X-Snapshot-ID", "X-Latest-Event-ID", "X-Next-Cursor", "ETag", "X-Batch-Count", "X-Size-Bytes", "X-Created-By", "X-Device-ID", "X-Author-Device-ID", "X-Snapshot-Version", "X-Has-More"},
		AllowCredentials: cfg.CORS.AllowCredentials,
		MaxAge:           300,
	})))
	r.Use(middleware.RequestID)
	r.Use(middleware.Telemetry)
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(chimw.Compress(5, "application/json"))
	r.Use(middleware.BodyLimit(cfg.Server.MaxJSONBodyBytes))
	r.Use(guard.global)

	sensitive := guard.sensitive
	public := guard.public

	collab := feature.Require(features.Collab && h.collab != nil)
	avatars := feature.Require(features.Avatars)
	verification := feature.Require(features.EmailVerification)
	passwordReset := feature.Require(features.PasswordReset)
	publicLinks := feature.Require(features.PublicLinks)
	profiles := feature.Require(features.PublicProfiles)
	agents := feature.Require(features.Agents)
	apidocs.SetSpec(GenerateOpenAPI())
	r.With(public).Group(apidocs.Routes)

	r.Get("/health", HealthCheck)
	r.Get("/ready", h.readiness.Check)
	r.Get("/meta/v1/capabilities", feature.CapabilitiesHandler(features, feature.Limits{
		MaxFileSize:             cfg.Sync.MaxFileSize,
		MaxUploadBytes:          cfg.Server.MaxUploadBytes,
		MaxJSONBodyBytes:        cfg.Server.MaxJSONBodyBytes,
		MaxDeltaBytes:           cfg.Protection.MaxDeltaBytes,
		AvatarMaxBytes:          cfg.Avatar.MaxBytes,
		BatchMaxItems:           file.BatchMaxItems,
		BatchMaxBytes:           file.BatchMaxBytes,
		MaxConcurrentUploads:    cfg.Protection.MaxConcurrentUploadsPerUser,
		UploadBytesPerHour:      cfg.Protection.UploadBytesPerHour,
		MaxEventStreamsPerUser:  cfg.Protection.MaxSSEPerUser,
		MaxCollabSocketsPerUser: cfg.Protection.MaxCollabPerUser,
		VaultQuotaBytes:         cfg.Tenancy.DefaultVaultQuota,
		MaxVaultsPerUser:        cfg.Tenancy.MaxVaultsPerUser,
		MaxDevicesPerUser:       cfg.Tenancy.MaxDevicesPerUser,
		Protection:              cfg.Protection.Level,
	}, Version, h.hasAnyAccount))

	r.Route("/auth/v1", func(r chi.Router) {
		r.With(sensitive).Post("/prelogin", h.auth.Prelogin)
		if features.EmailVerification {
			r.With(sensitive, guard.registrations).Post("/register/code", h.auth.SendRegistrationCode)
			r.With(sensitive).Post("/register", h.auth.Register)
		} else {
			r.Post("/register/code", feature.Disabled)
			r.With(sensitive, guard.registrations).Post("/register", h.auth.Register)
		}
		r.With(sensitive).Post("/login", h.auth.Login)
		r.With(sensitive).Post("/authorize", h.auth.Authorize)
		r.Post("/token", h.auth.Exchange)
		r.Post("/token/refresh", h.auth.Refresh)
		r.With(agents, sensitive).Post("/agent-token", h.agent.Exchange)
	})

	r.Route("/account/v1", func(r chi.Router) {
		r.With(verification).Get("/email/verify", h.account.VerifyEmailPage)
		r.With(verification, sensitive).Post("/email/verify", h.account.VerifyEmail)
		r.With(verification).Get("/email/confirm-change", h.account.ConfirmEmailChangePage)
		r.With(verification, sensitive).Post("/email/confirm-change", h.account.ConfirmEmailChange)
		r.With(passwordReset, sensitive).Post("/password/forgot", h.account.ForgotPassword)
		r.With(public).Get("/password/reset", h.accountPage.Show)
		r.With(passwordReset, sensitive).Post("/password/reset/code", h.account.ExchangeResetCode)
		r.With(sensitive).Post("/password/reset/prepare", h.account.PrepareResetPassword)
		r.With(sensitive).Post("/password/reset", h.account.ResetPassword)
	})

	r.Route(accountPagePath, func(r chi.Router) {
		ownPage := h.accountPage.SameOrigin
		withSite := h.accountPage.SameOriginOrSite
		r.With(withSite, public).Get("/session", h.accountPage.Session)
		r.With(ownPage, sensitive, accountpage.JSONOnly).Post("/session", h.accountPage.SignIn)
		r.With(ownPage, sensitive, accountpage.JSONOnly).Post("/session/link", h.accountPage.OpenLink)
		r.With(withSite, public).Delete("/session", h.accountPage.SignOut)
		r.Group(func(r chi.Router) {
			r.Use(ownPage)
			r.Use(h.accountPage.RequireSession)
			r.Use(guard.user)
			r.With(sensitive, accountpage.JSONOnly).Post("/me/email", h.account.RequestEmailChange)
			r.With(sensitive, accountpage.JSONOnly).Put("/me/password", h.account.ChangePassword)
			r.With(h.accountPage.RequireRecentSession).Get("/me/keys", h.account.GetKeys)
			r.With(sensitive, accountpage.JSONOnly).Put("/me/recovery", h.account.ReplaceRecoveryKey)
			r.Get("/me/deletion", h.deletion.Preview)
			r.With(sensitive, accountpage.JSONOnly).Post("/me/deletion", h.deletion.Delete)
		})
		r.Group(func(r chi.Router) {
			r.Use(withSite)
			r.Use(h.accountPage.RequireSession)
			r.Use(guard.user)
			r.Get("/me", h.account.Me)
			r.With(accountpage.JSONOnly).Patch("/me", h.account.UpdateProfile)
			r.With(verification, sensitive).Post("/me/email/verification", h.account.SendEmailVerification)
			r.With(avatars, guard.avatarBody, accountpage.ImageOnly).Put("/me/avatar", h.account.SetAvatar)
			r.With(avatars).Delete("/me/avatar", h.account.DeleteAvatar)
			r.Get("/sessions", h.accountPage.ListSessions)
			r.Delete("/sessions/{sessionID}", h.accountPage.EndSession)
			r.With(profiles, sensitive).Post("/github/start", h.profile.StartGitHub)
			r.With(profiles, sensitive, accountpage.JSONOnly).Post("/github", h.profile.ConnectGitHub)
			r.With(profiles).Delete("/github", h.profile.DisconnectGitHub)
			r.With(profiles).Get("/profile", h.profile.Get)
			r.With(profiles, accountpage.JSONOnly).Put("/profile", h.profile.Save)
			r.Get("/devices", h.device.List)
			r.With(accountpage.JSONOnly).Patch("/devices/{deviceID}", h.device.Update)
			r.Delete("/devices/{deviceID}", h.device.Revoke)
			if h.subscription != nil {
				r.Get("/usage", h.subscription.GetUsage)
				r.Get("/billing", h.subscription.GetBilling)
				r.Post("/billing/refresh", h.subscription.RefreshBilling)
				r.With(accountpage.JSONOnly).Post("/billing/checkout", h.subscription.CreateCheckout)
				r.With(accountpage.JSONOnly).Post("/billing/portal", h.subscription.OpenPortal)
			}
		})
	})

	r.With(avatars, public).Get("/avatars/v1/{userID}/{file}", h.account.ServeAvatar)
	r.With(profiles, public).Get("/profiles/v1/{login}", h.profile.Published)
	r.With(profiles, avatars, public).Get("/profiles/v1/{login}/avatar/{file}", h.profile.Avatar)
	r.With(public).Get("/team-images/v1/{teamID}/{file}", h.team.ServeImage)
	r.Handle("/assets/v1/*", pages.Assets())
	r.With(public).Get("/sign-in", h.signIn.Show)
	r.With(public).Get("/account", h.accountPage.Show)
	r.With(public).Get("/invite/{token}", h.invite.InvitePage)
	r.With(sensitive).Post("/invite/{token}/decline", h.invite.DeclinePage)
	r.With(public).Get("/team-invite/{token}", h.team.InvitePage)
	r.With(sensitive).Post("/team-invite/{token}/decline", h.team.DeclineInvitePage)
	r.With(publicLinks, public).Get("/s/{shareID}", h.share.Page)
	r.With(publicLinks, public).Get("/share/v1/{shareID}", h.share.Content)
	r.With(publicLinks).Handle("/share-assets/*", share.Assets())
	r.With(publicLinks, public).Get("/template/v1/market", h.template.Market)
	r.With(publicLinks, public).Get("/template/v1/{slug}", h.template.Public)
	r.With(sensitive).Get("/invites/v1/{token}", h.invite.Preview)
	r.With(sensitive).Get("/team-invites/v1/{token}", h.team.PreviewInvite)

	r.Group(func(r chi.Router) {
		r.Use(httpx.AuthMiddleware(h.tokens))
		r.Use(httpx.DeviceMiddleware)
		r.Use(h.agentGate.middleware)
		r.Use(guard.user)
		r.Post("/auth/v1/logout", h.auth.Logout)

		r.Post("/account/v1/page-link", h.accountPage.CreateLink)
		r.With(guard.heavy).Get("/account/v1/overview", h.overview.Account)
		r.With(guard.accountStreams).Get("/account/v1/events", h.accountSSE.Events)

		r.Route("/account/v1/me", func(r chi.Router) {
			r.Get("/", h.account.Me)
			r.Patch("/", h.account.UpdateProfile)
			r.With(sensitive).Put("/password", h.account.ChangePassword)
			r.With(sensitive).Post("/email", h.account.RequestEmailChange)
			r.With(verification, sensitive).Post("/email/verification", h.account.SendEmailVerification)
			r.With(avatars, guard.avatarBody).Put("/avatar", h.account.SetAvatar)
			r.With(avatars).Delete("/avatar", h.account.DeleteAvatar)
			r.Put("/public-key", h.key.SetPublicKey)
			r.Get("/keys", h.account.GetKeys)
			r.With(sensitive).Put("/keys", h.account.SetupKeys)
			r.With(sensitive).Get("/recovery", h.account.GetRecoveryKey)
			r.Put("/recovery", h.account.SetRecoveryKey)
		})
		r.Get("/users/v1/{userID}/public-key", h.key.GetPublicKey)

		r.Route("/devices/v1", func(r chi.Router) {
			r.Get("/", h.device.List)
			r.Get("/{deviceID}", h.device.Get)
			r.Delete("/{deviceID}", h.device.Revoke)
			r.Patch("/{deviceID}", h.device.Update)
		})

		if h.subscription != nil {
			r.Route("/subscription/v1", func(r chi.Router) {
				r.Post("/checkout", h.subscription.CreateCheckout)
				r.Get("/status", h.subscription.GetStatus)
				r.Get("/usage", h.subscription.GetUsage)
			})
		}

		r.Route("/teams/v1", func(r chi.Router) {
			r.Get("/", h.team.List)
			r.Post("/", h.team.Create)
			r.Get("/invites", h.team.ListMyInvites)
			r.Post("/invites/accept", h.team.AcceptInvite)
			r.Post("/invites/decline", h.team.DeclineInvite)
			r.Route("/{teamID}", func(r chi.Router) {
				r.Get("/", h.team.Get)
				r.Patch("/", h.team.Update)
				r.Delete("/", h.team.Delete)
				r.With(guard.avatarBody).Put("/image", h.team.SetImage)
				r.Delete("/image", h.team.DeleteImage)
				r.Route("/members", func(r chi.Router) {
					r.Get("/", h.team.ListMembers)
					r.Patch("/{userID}", h.team.UpdateMember)
					r.Delete("/{userID}", h.team.RemoveMember)
				})
				r.Route("/invites", func(r chi.Router) {
					r.Get("/", h.team.ListInvites)
					r.Post("/", h.team.CreateInvite)
					r.Delete("/{inviteID}", h.team.DeleteInvite)
				})
				r.Get("/vaults/", h.team.ListVaults)
				r.Post("/vaults/{vaultID}/members", h.team.AddVaultMember)
				r.Patch("/vaults/{vaultID}/members/{userID}", h.team.UpdateVaultMember)
				r.Delete("/vaults/{vaultID}/members/{userID}", h.team.RemoveVaultMember)
			})
		})

		r.Route("/vaults/v1", func(r chi.Router) {
			r.With(guard.vaultSummary).Get("/", h.vault.List)
			r.Post("/", h.vault.Create)

			r.Get("/invites", h.invite.ListMyInvites)
			r.Post("/invites/accept", h.invite.Accept)

			r.Route("/{vaultID}", func(r chi.Router) {
				r.Get("/", h.vault.Get)
				r.With(guard.heavy).Get("/overview", h.overview.Vault)
				r.Patch("/", h.vault.Update)
				r.Delete("/", h.vault.Delete)

				r.Route("/members", func(r chi.Router) {
					r.Get("/", h.member.List)
					r.Patch("/{userID}", h.member.UpdateRole)
					r.Delete("/{userID}", h.member.Remove)
				})

				r.Route("/invites", func(r chi.Router) {
					r.Get("/", h.invite.ListByVault)
					r.Post("/", h.invite.Create)
					r.Delete("/{inviteID}", h.invite.Delete)
				})

				r.Route("/keys", func(r chi.Router) {
					r.Get("/me", h.key.GetMine)
					r.Put("/me", h.key.PutMine)
					r.Get("/pending", h.key.ListPending)
					r.Put("/{userID}", h.key.Grant)
				})

				r.Route("/groups", func(r chi.Router) {
					r.Get("/", h.access.ListGroups)
					r.Post("/", h.access.CreateGroup)
					r.Patch("/{groupID}", h.access.UpdateGroup)
					r.Delete("/{groupID}", h.access.DeleteGroup)
				})

				r.Route("/access", func(r chi.Router) {
					r.Get("/", h.access.ListRules)
					r.Put("/", h.access.PutRule)
				})

				r.With(agents).Route("/agents", func(r chi.Router) {
					r.Get("/", h.agent.List)
					r.Post("/", h.agent.Create)
					r.Get("/{agentID}/changes", h.agent.Changes)
					r.Patch("/{agentID}", h.agent.Update)
					r.Delete("/{agentID}", h.agent.Delete)
				})
			})
		})

		r.Group(func(r chi.Router) {
			r.Route("/sync/v1/vaults/{vaultID}", func(r chi.Router) {
				r.With(guard.upload).Post("/files", h.file.UploadSnapshot)
				r.Get("/files", h.file.DownloadSnapshot)
				r.Delete("/files", h.file.DeleteFile)
				r.With(guard.batch).Post("/files/batch", h.file.BatchDownload)
				r.Post("/files/deltas", h.file.UploadDelta)
				r.Get("/files/deltas", h.file.DownloadDeltas)
				r.Post("/files/rename", h.file.RenameFile)
				r.Post("/files/restore", h.file.RestoreFile)
				r.Post("/files/bulk", h.file.BulkGetFileInfo)
				r.Get("/files/info", h.file.GetFileInfo)
				r.With(guard.heavy).Get("/state", h.file.GetVaultState)
				r.With(guard.firstPage(guard.heavy)).Get("/files/list", h.file.ListFiles)
				r.Get("/files/history", h.file.GetHistory)
				r.With(guard.heavy).Get("/history/usage", h.file.GetHistoryUsage)
				r.Post("/history/purge", h.file.PurgeHistory)
				r.Get("/changes", h.file.ListChanges)
				r.Put("/cursor", h.file.UpdateCursor)
				r.With(publicLinks).Route("/shares", func(r chi.Router) {
					r.Get("/", h.share.List)
					r.Post("/", h.share.Create)
					r.With(guard.heavy, guard.upload).Put("/{shareID}/content", h.share.Publish)
					r.Patch("/{shareID}", h.share.Update)
					r.Delete("/{shareID}", h.share.Revoke)
				})
				r.Route("/templates", func(r chi.Router) {
					r.Get("/", h.template.List)
					r.With(guard.heavy).Post("/", h.template.Create)
					r.Get("/{templateID}/payload", h.template.GetPayload)
					r.With(guard.heavy).Put("/{templateID}/payload", h.template.ReplacePayload)
					r.Patch("/{templateID}", h.template.Update)
					r.Delete("/{templateID}", h.template.Delete)
				})
				r.With(guard.streams).Get("/events", h.sse.Events)
				r.With(collab).Get("/presence", collabHandlerFunc(h.collab, (*realtime.CollabHandler).GetVaultPresence))
				r.With(collab).Post("/collab/tickets", collabHandlerFunc(h.collab, (*realtime.CollabHandler).CreateTicket))
				r.With(collab).Get("/collab/peers", collabHandlerFunc(h.collab, (*realtime.CollabHandler).GetPeers))
			})
		})
	})

	r.With(collab).Get("/sync/v1/vaults/{vaultID}/collab", collabHandlerFunc(h.collab, (*realtime.CollabHandler).Connect))

	if h.subscription != nil {
		r.Post("/webhooks/stripe", h.subscription.HandleWebhook)
	}

	return r
}

func forAccountPage(accountPage, others func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		onAccountPage, elsewhere := accountPage(next), others(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, accountPagePath+"/") {
				onAccountPage.ServeHTTP(w, r)
				return
			}
			elsewhere.ServeHTTP(w, r)
		})
	}
}

func collabHandlerFunc(h *realtime.CollabHandler, method func(*realtime.CollabHandler, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	if h == nil {
		return feature.Disabled
	}
	return func(w http.ResponseWriter, r *http.Request) {
		method(h, w, r)
	}
}
