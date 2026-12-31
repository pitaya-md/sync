package feature

import (
	"context"
	"net/http"
	"sync/atomic"

	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type Set struct {
	TenancyMode       string
	VaultCreation     string
	RegistrationMode  string
	Mail              bool
	EmailVerification bool
	PasswordReset     bool
	Collab            bool
	Avatars           bool
	Guests            bool
	PublicLinks       bool
	Agents            bool
	PublicProfiles    bool
	Subscription      bool
}

type Limits struct {
	MaxFileSize             int64  `json:"max_file_size"`
	MaxUploadBytes          int64  `json:"max_upload_bytes"`
	MaxJSONBodyBytes        int64  `json:"max_json_body_bytes"`
	MaxDeltaBytes           int64  `json:"max_delta_bytes"`
	AvatarMaxBytes          int64  `json:"avatar_max_bytes"`
	BatchMaxItems           int    `json:"batch_max_items"`
	BatchMaxBytes           int64  `json:"batch_max_bytes"`
	MaxConcurrentUploads    int    `json:"max_concurrent_uploads_per_user,omitempty"`
	UploadBytesPerHour      int64  `json:"upload_bytes_per_hour,omitempty"`
	MaxEventStreamsPerUser  int    `json:"max_event_streams_per_user,omitempty"`
	MaxCollabSocketsPerUser int    `json:"max_collab_sockets_per_user,omitempty"`
	VaultQuotaBytes         int64  `json:"default_vault_quota_bytes,omitempty"`
	MaxVaultsPerUser        int    `json:"max_vaults_per_user,omitempty"`
	MaxDevicesPerUser       int    `json:"max_devices_per_user,omitempty"`
	Protection              string `json:"protection"`
}

func FromConfig(cfg *config.Config) Set {
	return Set{
		TenancyMode:       cfg.Tenancy.Mode,
		VaultCreation:     cfg.Tenancy.VaultCreation,
		RegistrationMode:  cfg.Auth.RegistrationMode,
		Mail:              cfg.MailEnabled(),
		EmailVerification: cfg.Feature.EmailVerification,
		PasswordReset:     cfg.Feature.PasswordReset,
		Collab:            cfg.Feature.Collab,
		Avatars:           cfg.Feature.Avatars,
		Guests:            cfg.Feature.Guests,
		PublicLinks:       cfg.Feature.PublicLinks,
		Agents:            cfg.Feature.Agents,
		PublicProfiles:    cfg.GitHubEnabled(),
		Subscription:      cfg.Subscription.Enabled,
	}
}

func (s Set) MultiTenant() bool {
	return s.TenancyMode == "multi"
}

func Require(enabled bool) func(http.Handler) http.Handler {
	if enabled {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(http.Handler) http.Handler { return http.HandlerFunc(Disabled) }
}

func Disabled(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteErrorWithCode(w, http.StatusNotFound, "feature disabled on this server", "feature_disabled")
}

const (
	ProtocolMin = 1
	ProtocolMax = 1
	Product     = "pitaya-sync"
)

type protocolRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

type capabilities struct {
	Product     string         `json:"product"`
	Version     string         `json:"version"`
	Protocol    protocolRange  `json:"protocol"`
	TenancyMode string         `json:"tenancy_mode"`
	Features    map[string]any `json:"features"`
	Limits      Limits         `json:"limits"`
}

type AccountLookup func(ctx context.Context) (bool, error)

func CapabilitiesHandler(set Set, limits Limits, version string, hasAnyAccount AccountLookup) http.HandlerFunc {
	registration := RegistrationStatus(set, hasAnyAccount)
	return func(w http.ResponseWriter, r *http.Request) {
		firstAccount, available, err := registration(r.Context())
		if err != nil {
			httpx.WriteErrorWithCode(w, http.StatusServiceUnavailable, "database unavailable", "database_unavailable")
			return
		}
		if firstAccount {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=60")
		}
		httpx.WriteJSON(w, http.StatusOK, capabilities{
			Product: Product,
			Version: version,
			Protocol: protocolRange{
				Min: ProtocolMin,
				Max: ProtocolMax,
			},
			TenancyMode: set.TenancyMode,
			Features: map[string]any{
				"collab":                 set.Collab,
				"avatars":                set.Avatars,
				"guests":                 set.Guests,
				"public_links":           set.PublicLinks,
				"agents":                 set.Agents,
				"agent_editing":          set.Agents,
				"email":                  set.Mail,
				"email_invites":          set.Mail,
				"email_verification":     set.EmailVerification,
				"password_reset":         set.PasswordReset,
				"registration_code":      set.EmailVerification,
				"public_profiles":        set.PublicProfiles,
				"subscription":           set.Subscription,
				"vault_summary":          true,
				"history_cleanup":        true,
				"account_events":         true,
				"teams":                  true,
				"team_invite_vaults":     true,
				"team_vault_members":     true,
				"registration_mode":      set.RegistrationMode,
				"registration_available": available,
				"first_account":          firstAccount,
				"account_page":           true,
				"browser_sign_in":        true,
				"vault_creation":         set.VaultCreation,
			},
			Limits: limits,
		})
	}
}

func RegistrationStatus(set Set, hasAnyAccount AccountLookup) func(ctx context.Context) (firstAccount, available bool, err error) {
	var accountsExist atomic.Bool
	return func(ctx context.Context) (bool, bool, error) {
		firstAccount := false
		if !accountsExist.Load() {
			has, err := hasAnyAccount(ctx)
			if err != nil {
				return false, false, err
			}
			if has {
				accountsExist.Store(true)
			}
			firstAccount = !has
		}
		return firstAccount, registrationAvailable(set.RegistrationMode, firstAccount), nil
	}
}

func registrationAvailable(mode string, firstAccount bool) bool {
	switch mode {
	case "closed":
		return false
	case "first-user":
		return firstAccount
	default:
		return true
	}
}
