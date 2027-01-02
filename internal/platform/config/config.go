package config

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	Server         ServerConfig       `envPrefix:"SERVER_"`
	Database       DatabaseConfig     `envPrefix:"DATABASE_"`
	S3             S3Config           `env:"-"`
	Auth           AuthConfig         `envPrefix:"AUTH_"`
	VaultKeySecret string             `env:"VAULT_KEY_SECRET"`
	VaultKey       []byte             `env:"-"`
	RateLimit      RateLimitConfig    `envPrefix:"RATE_LIMIT_"`
	LogLevel       string             `env:"LOG_LEVEL" envDefault:"info"`
	CORS           CORSConfig         `envPrefix:"CORS_"`
	Sync           SyncConfig         `envPrefix:"SYNC_"`
	Collab         CollabConfig       `envPrefix:"COLLAB_"`
	Subscription   SubscriptionConfig `envPrefix:"SUBSCRIPTION_"`
	DevOps         DevOpsConfig       `envPrefix:"DEVOPS_"`
	Mail           MailConfig         `envPrefix:"MAIL_"`
	GitHub         GitHubConfig       `envPrefix:"GITHUB_"`
	Avatar         AvatarConfig       `envPrefix:"AVATAR_"`
	Feature        FeatureConfig      `envPrefix:"FEATURE_"`
	Jobs           JobsConfig         `envPrefix:"JOBS_"`
	Tenancy        TenancyConfig
	Protection     ProtectionConfig `envPrefix:"PROTECTION_"`
	Deployment     string           `env:"DEPLOYMENT" envDefault:"single"`
	ProxyRaw       string           `env:"PROXY"`
	Proxy          ProxyConfig      `env:"-"`
	Bus            string           `env:"-"`
	FeaturesRaw    []string         `env:"FEATURES" envSeparator:","`
	UseFakeRepos   bool             `env:"USE_FAKE_REPOS"`
	Warnings       []string         `env:"-"`
}

type ServerConfig struct {
	Environment       string        `env:"ENV" envDefault:"development"`
	Host              string        `env:"HOST" envDefault:"0.0.0.0"`
	Port              int           `env:"PORT" envDefault:"8080"`
	ShutdownTimeout   time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"15s"`
	ReadTimeout       time.Duration `env:"READ_TIMEOUT" envDefault:"15s"`
	ReadHeaderTimeout time.Duration `env:"READ_HEADER_TIMEOUT" envDefault:"5s"`
	IdleTimeout       time.Duration `env:"IDLE_TIMEOUT" envDefault:"60s"`
	TrustProxyHeaders bool          `env:"-"`
	MaxJSONBodyBytes  int64         `env:"MAX_JSON_BODY"`
	MaxUploadBytes    int64         `env:"MAX_UPLOAD_BODY"`
	PublicURL         string        `env:"PUBLIC_URL"`
	SiteURL           string        `env:"SITE_URL"`
	DrainDelay        time.Duration `env:"DRAIN_DELAY" envDefault:"0s"`
}

type DatabaseConfig struct {
	URL             string        `env:"URL" envDefault:"postgres://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable"`
	MaxConns        int32         `env:"MAX_CONNS"`
	MinConns        int32         `env:"MIN_CONNS"`
	MaxConnLifetime time.Duration `env:"MAX_CONN_LIFETIME" envDefault:"1h"`
	MaxConnIdleTime time.Duration `env:"MAX_CONN_IDLE_TIME"`
	MigrationsPath  string        `env:"MIGRATIONS_PATH"`
	MigrateOnStart  bool          `env:"MIGRATE_ON_START"`
}

type S3Config struct {
	Backend               string
	Path                  string
	Endpoint              string
	AccessKey             string
	SecretKey             string
	Bucket                string
	UseSSL                bool
	Region                string
	CreateBucket          bool
	MaxConcurrentRequests int
}

type AuthConfig struct {
	AccessTokenSecret  string        `env:"ACCESS_TOKEN_SECRET" envDefault:"change-me-in-production"`
	AccessTokenExpiry  time.Duration `env:"ACCESS_TOKEN_EXPIRY" envDefault:"15m"`
	RefreshTokenExpiry time.Duration `env:"REFRESH_TOKEN_EXPIRY" envDefault:"2160h"`
	Issuer             string        `env:"ISSUER" envDefault:"pitaya-sync"`
	RegistrationMode   string        `env:"REGISTRATION_MODE" envDefault:"open"`
}

type RateLimitConfig struct {
	RequestsPerSecond          float64 `env:"REQUESTS_PER_SECOND"`
	Burst                      int     `env:"BURST"`
	SensitiveRequestsPerSecond float64 `env:"SENSITIVE_REQUESTS_PER_SECOND"`
	SensitiveBurst             int     `env:"SENSITIVE_BURST"`
}

type CORSConfig struct {
	AllowedOrigins   []string `env:"ALLOWED_ORIGINS" envDefault:"*" envSeparator:","`
	AllowCredentials bool     `env:"ALLOW_CREDENTIALS"`
}

type SyncConfig struct {
	MaxDeltasBeforeSnapshot int           `env:"MAX_DELTAS_BEFORE_SNAPSHOT" envDefault:"10"`
	MaxDeltaSizeRatio       float64       `env:"MAX_DELTA_SIZE_RATIO" envDefault:"0.5"`
	MaxFileSize             int64         `env:"MAX_FILE_SIZE"`
	MaxSnapshotsPerFile     int           `env:"MAX_SNAPSHOTS_PER_FILE" envDefault:"50"`
	EventRetention          time.Duration `env:"EVENT_RETENTION" envDefault:"720h"`
}

type CollabConfig struct {
	MaxPeersPerRoom int           `env:"MAX_PEERS_PER_ROOM" envDefault:"10"`
	FlushInterval   time.Duration `env:"FLUSH_INTERVAL" envDefault:"2s"`
	MaxBufBytes     int           `env:"MAX_BUF_BYTES" envDefault:"4194304"`
}

type SubscriptionConfig struct {
	Enabled             bool          `env:"ENABLED"`
	StripeSecretKey     string        `env:"STRIPE_SECRET_KEY"`
	StripePriceID       string        `env:"STRIPE_PRICE_ID"`
	StripeWebhookSecret string        `env:"STRIPE_WEBHOOK_SECRET"`
	CacheTTL            time.Duration `env:"CACHE_TTL" envDefault:"60s"`
	RenewalGrace        time.Duration `env:"RENEWAL_GRACE" envDefault:"48h"`
	FreeStorageRaw      string        `env:"FREE_STORAGE"`
	DragonStorageRaw    string        `env:"DRAGON_STORAGE"`
	FreeStorage         int64         `env:"-"`
	DragonStorage       int64         `env:"-"`
	FreeVaults          int           `env:"FREE_VAULTS" envDefault:"3"`
	DragonVaults        int           `env:"DRAGON_VAULTS" envDefault:"5"`
	FreeDevices         int           `env:"FREE_DEVICES" envDefault:"5"`
	DragonDevices       int           `env:"DRAGON_DEVICES" envDefault:"8"`
}

type DevOpsConfig struct {
	DiscordWebhookURL string        `env:"DISCORD_WEBHOOK_URL"`
	DiscordUsername   string        `env:"DISCORD_USERNAME" envDefault:"Pitaya DevOps"`
	DiscordTimeout    time.Duration `env:"DISCORD_TIMEOUT" envDefault:"5s"`
}

type MailConfig struct {
	Driver       string        `env:"DRIVER" envDefault:"none"`
	ResendAPIKey string        `env:"RESEND_API_KEY"`
	ResendURL    string        `env:"RESEND_URL" envDefault:"https://api.resend.com/emails"`
	Host         string        `env:"HOST"`
	Port         int           `env:"PORT" envDefault:"587"`
	Username     string        `env:"USERNAME"`
	Password     string        `env:"PASSWORD"`
	From         string        `env:"FROM" envDefault:"Pitaya <no-reply@localhost>"`
	TLSMode      string        `env:"TLS_MODE" envDefault:"starttls"`
	Timeout      time.Duration `env:"TIMEOUT" envDefault:"15s"`
}

type GitHubConfig struct {
	ClientID     string `env:"CLIENT_ID"`
	ClientSecret string `env:"CLIENT_SECRET"`
	URL          string `env:"URL" envDefault:"https://github.com"`
	APIURL       string `env:"API_URL" envDefault:"https://api.github.com"`
}

type AvatarConfig struct {
	MaxBytes int64 `env:"MAX_BYTES" envDefault:"5242880"`
	Size     int   `env:"SIZE" envDefault:"256"`
}

type FeatureConfig struct {
	Collab               bool   `env:"-"`
	Avatars              bool   `env:"-"`
	Guests               bool   `env:"-"`
	PublicLinks          bool   `env:"-"`
	Agents               bool   `env:"-"`
	EmailVerificationRaw string `env:"EMAIL_VERIFICATION" envDefault:"auto"`
	PasswordResetRaw     string `env:"PASSWORD_RESET" envDefault:"auto"`
	EmailVerification    bool   `env:"-"`
	PasswordReset        bool   `env:"-"`
}

type JobsConfig struct {
	SweepInterval time.Duration `env:"SWEEP_INTERVAL" envDefault:"1h"`
}

type TenancyConfig struct {
	Mode                 string `env:"TENANCY_MODE" envDefault:"single"`
	VaultCreation        string `env:"VAULT_CREATION" envDefault:"everyone"`
	DefaultVaultQuotaRaw string `env:"TENANCY_DEFAULT_VAULT_QUOTA"`
	DefaultVaultQuota    int64  `env:"-"`
	MaxVaultsPerUser     int    `env:"TENANCY_MAX_VAULTS_PER_USER"`
	MaxDevicesPerUser    int    `env:"TENANCY_MAX_DEVICES_PER_USER"`
	MaxPendingInvites    int    `env:"TENANCY_MAX_PENDING_INVITES_PER_VAULT"`
	MaxSharesPerVault    int    `env:"TENANCY_MAX_SHARES_PER_VAULT"`
}

func Load() (*Config, error) {
	cfg, _, err := LoadWithSources()
	return cfg, err
}

func LoadWithSources() (*Config, []Setting, error) {
	if err := expandSecretFiles(os.LookupEnv, os.Setenv); err != nil {
		return nil, nil, err
	}
	cfg := &Config{}
	if err := env.ParseWithOptions(cfg, env.Options{Prefix: "PITAYA_"}); err != nil {
		return nil, nil, fmt.Errorf("parsing environment: %w", err)
	}

	storage, storageErr := resolveStorageConfig()
	cfg.S3 = storage

	normalize(cfg)
	applied := map[string]string{}
	if err := applyProfilesTracked(cfg, os.LookupEnv, applied); err != nil {
		return nil, nil, errors.Join(err, storageErr)
	}
	if err := errors.Join(storageErr, cfg.Validate()); err != nil {
		return nil, nil, err
	}
	return cfg, describeSettings(cfg, os.LookupEnv, applied), nil
}

func normalize(cfg *Config) {
	cfg.Server.Environment = strings.ToLower(strings.TrimSpace(cfg.Server.Environment))
	cfg.LogLevel = strings.ToLower(strings.TrimSpace(cfg.LogLevel))
	cfg.Server.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.Server.PublicURL), "/")
	cfg.Server.SiteURL = strings.TrimRight(strings.TrimSpace(cfg.Server.SiteURL), "/")
	cfg.Auth.RegistrationMode = strings.ToLower(strings.TrimSpace(cfg.Auth.RegistrationMode))
	cfg.DevOps.DiscordWebhookURL = strings.TrimSpace(cfg.DevOps.DiscordWebhookURL)
	cfg.DevOps.DiscordUsername = strings.TrimSpace(cfg.DevOps.DiscordUsername)
	cfg.GitHub.ClientID = strings.TrimSpace(cfg.GitHub.ClientID)
	cfg.GitHub.ClientSecret = strings.TrimSpace(cfg.GitHub.ClientSecret)
	cfg.GitHub.URL = strings.TrimRight(strings.TrimSpace(cfg.GitHub.URL), "/")
	cfg.GitHub.APIURL = strings.TrimRight(strings.TrimSpace(cfg.GitHub.APIURL), "/")
	cfg.Mail.Driver = strings.ToLower(strings.TrimSpace(cfg.Mail.Driver))
	cfg.Mail.Host = strings.TrimSpace(cfg.Mail.Host)
	cfg.Mail.From = strings.TrimSpace(cfg.Mail.From)
	cfg.Mail.TLSMode = strings.ToLower(strings.TrimSpace(cfg.Mail.TLSMode))
	cfg.Tenancy.Mode = strings.ToLower(strings.TrimSpace(cfg.Tenancy.Mode))
	cfg.Tenancy.VaultCreation = strings.ToLower(strings.TrimSpace(cfg.Tenancy.VaultCreation))
	origins := make([]string, 0, len(cfg.CORS.AllowedOrigins))
	for _, origin := range cfg.CORS.AllowedOrigins {
		if trimmed := strings.TrimSpace(origin); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	cfg.CORS.AllowedOrigins = origins
}

func (cfg *Config) GitHubEnabled() bool {
	return cfg.GitHub.ClientID != ""
}

func (cfg *Config) MailEnabled() bool {
	return cfg.Mail.Driver != "none"
}

func (cfg *Config) resolveFeatures() error {
	verification, err := resolveMailFeature("PITAYA_FEATURE_EMAIL_VERIFICATION", cfg.Feature.EmailVerificationRaw, cfg.MailEnabled())
	if err != nil {
		return err
	}
	reset, err := resolveMailFeature("PITAYA_FEATURE_PASSWORD_RESET", cfg.Feature.PasswordResetRaw, cfg.MailEnabled())
	if err != nil {
		return err
	}
	cfg.Feature.EmailVerification = verification
	cfg.Feature.PasswordReset = reset

	if cfg.Tenancy.Mode != "single" && cfg.Tenancy.Mode != "multi" {
		return fmt.Errorf("PITAYA_TENANCY_MODE must be single or multi")
	}
	if cfg.Tenancy.VaultCreation != "everyone" && cfg.Tenancy.VaultCreation != "admins" {
		return fmt.Errorf("PITAYA_VAULT_CREATION must be everyone or admins")
	}
	return nil
}

func resolveMailFeature(name string, raw string, mailEnabled bool) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return mailEnabled, nil
	case "false", "0", "off":
		return false, nil
	case "true", "1", "on":
		if !mailEnabled {
			return false, fmt.Errorf("%s requires PITAYA_MAIL_DRIVER to be log, smtp, or resend", name)
		}
		return true, nil
	default:
		return false, fmt.Errorf("%s must be auto, true, or false", name)
	}
}

func (cfg *Config) Validate() error {
	cfg.Server.Environment = cmp.Or(cfg.Server.Environment, "development")
	cfg.LogLevel = cmp.Or(cfg.LogLevel, "info")
	cfg.Auth.RegistrationMode = cmp.Or(cfg.Auth.RegistrationMode, "open")
	cfg.DevOps.DiscordUsername = cmp.Or(cfg.DevOps.DiscordUsername, "Pitaya DevOps")
	return errors.Join(
		cfg.validateLogLevel(),
		cfg.validatePublicURL(),
		cfg.validateSiteURL(),
		cfg.validateDatabase(),
		cfg.validateStorage(),
		cfg.validateSecret(),
		cfg.resolveVaultKey(),
		cfg.validateAuth(),
		cfg.validateMail(),
		cfg.resolveFeatures(),
		cfg.validateGitHub(),
		cfg.validateLimits(),
		cfg.validateCORS(),
		cfg.validateSubscription(),
		cfg.validateDevOps(),
	)
}

func (cfg *Config) production() bool {
	return cfg.Server.Environment == "production"
}

func (cfg *Config) validateLogLevel() error {
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("PITAYA_LOG_LEVEL must be debug, info, warn, or error")
	}
}

func (cfg *Config) validatePublicURL() error {
	if cfg.Server.PublicURL == "" {
		cfg.Server.PublicURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
	}
	if cfg.production() && strings.HasPrefix(cfg.Server.PublicURL, "http://localhost") {
		return fmt.Errorf("PITAYA_SERVER_PUBLIC_URL must be the address that the devices use, such as https://sync.example.com or http://192.168.1.10:8080")
	}
	public, err := url.Parse(cfg.Server.PublicURL)
	if err != nil || public.Hostname() == "" || (public.Scheme != "http" && public.Scheme != "https") {
		return fmt.Errorf("PITAYA_SERVER_PUBLIC_URL %q must start with https:// or http:// and have a host, such as https://sync.example.com", cfg.Server.PublicURL)
	}
	if !cfg.production() {
		return nil
	}
	if public.Path != "" || public.RawQuery != "" || public.Fragment != "" {
		cfg.Warnings = append(cfg.Warnings, "PITAYA_SERVER_PUBLIC_URL has a path; the server answers at the root of its address, so use only the scheme and the host")
	}
	if public.Scheme == "http" && !IsPrivateHost(public.Hostname()) {
		cfg.Warnings = append(cfg.Warnings, "PITAYA_SERVER_PUBLIC_URL uses http on a public address; use https, because others on the way can read what http carries")
	}
	if public.Scheme == "https" && cfg.Proxy.Mode == ProxyNone {
		cfg.Warnings = append(cfg.Warnings, "PITAYA_SERVER_PUBLIC_URL uses https, which a proxy in front of the server provides, but PITAYA_PROXY is none; the limits then count every person as one. Use PITAYA_PROXY=hops:1 behind one proxy, or cloudflare")
	}
	return nil
}

func (cfg *Config) validateDatabase() error {
	if !cfg.production() {
		return nil
	}
	if cfg.UseFakeRepos {
		return fmt.Errorf("PITAYA_USE_FAKE_REPOS cannot be used in production")
	}
	if cfg.Database.URL == developmentDatabaseURL {
		return fmt.Errorf("PITAYA_DATABASE_URL is required in production")
	}
	return nil
}

func (cfg *Config) validateAuth() error {
	if cfg.Auth.RegistrationMode != "open" && cfg.Auth.RegistrationMode != "first-user" && cfg.Auth.RegistrationMode != "closed" {
		return fmt.Errorf("PITAYA_AUTH_REGISTRATION_MODE must be open, first-user, or closed")
	}
	if cfg.Auth.Issuer == "pitaya-agent" {
		return fmt.Errorf("PITAYA_AUTH_ISSUER must not be pitaya-agent")
	}
	return nil
}

func (cfg *Config) validateMail() error {
	switch cfg.Mail.Driver {
	case "none", "log":
	case "resend":
		if strings.TrimSpace(cfg.Mail.ResendAPIKey) == "" || cfg.Mail.From == "" {
			return fmt.Errorf("PITAYA_MAIL_DRIVER=resend requires PITAYA_MAIL_RESEND_API_KEY and PITAYA_MAIL_FROM")
		}
	case "smtp":
		if cfg.Mail.Host == "" || cfg.Mail.Port <= 0 || cfg.Mail.From == "" {
			return fmt.Errorf("PITAYA_MAIL_DRIVER=smtp requires PITAYA_MAIL_HOST, PITAYA_MAIL_PORT and PITAYA_MAIL_FROM")
		}
		if cfg.Mail.TLSMode != "starttls" && cfg.Mail.TLSMode != "tls" && cfg.Mail.TLSMode != "none" {
			return fmt.Errorf("PITAYA_MAIL_TLS_MODE must be starttls, tls, or none")
		}
	default:
		return fmt.Errorf("PITAYA_MAIL_DRIVER must be none, log, smtp, or resend")
	}
	return nil
}

func (cfg *Config) validateGitHub() error {
	if (cfg.GitHub.ClientID == "") != (cfg.GitHub.ClientSecret == "") {
		return fmt.Errorf("PITAYA_GITHUB_CLIENT_ID and PITAYA_GITHUB_CLIENT_SECRET must be set together")
	}
	if cfg.GitHubEnabled() && cfg.Server.SiteURL == "" {
		return fmt.Errorf("PITAYA_GITHUB_CLIENT_ID requires PITAYA_SERVER_SITE_URL")
	}
	return nil
}

func (cfg *Config) validateLimits() error {
	if cfg.Jobs.SweepInterval < time.Second {
		return fmt.Errorf("PITAYA_JOBS_SWEEP_INTERVAL must be at least 1s")
	}
	if cfg.Avatar.MaxBytes <= 0 || cfg.Avatar.Size < 32 || cfg.Avatar.Size > 1024 {
		return fmt.Errorf("PITAYA_AVATAR_MAX_BYTES must be positive and PITAYA_AVATAR_SIZE between 32 and 1024")
	}
	if cfg.Server.MaxJSONBodyBytes < 0 {
		return fmt.Errorf("PITAYA_SERVER_MAX_JSON_BODY must be non-negative")
	}
	if cfg.Server.MaxUploadBytes < 0 {
		return fmt.Errorf("PITAYA_SERVER_MAX_UPLOAD_BODY must be non-negative")
	}
	return nil
}

func (cfg *Config) validateCORS() error {
	if cfg.CORS.AllowCredentials && slices.Contains(cfg.CORS.AllowedOrigins, "*") {
		return fmt.Errorf("PITAYA_CORS_ALLOW_CREDENTIALS requires explicit PITAYA_CORS_ALLOWED_ORIGINS instead of *")
	}
	return nil
}

func (cfg *Config) validateSubscription() error {
	if !cfg.Subscription.Enabled || !cfg.production() {
		return nil
	}
	var problems []error
	for _, required := range []struct{ name, value string }{
		{"PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY", cfg.Subscription.StripeSecretKey},
		{"PITAYA_SUBSCRIPTION_STRIPE_PRICE_ID", cfg.Subscription.StripePriceID},
		{"PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET", cfg.Subscription.StripeWebhookSecret},
		{"PITAYA_SERVER_SITE_URL", cfg.Server.SiteURL},
	} {
		if required.value == "" {
			problems = append(problems, fmt.Errorf("%s is required when subscription is enabled", required.name))
		}
	}
	return errors.Join(problems...)
}

func (cfg *Config) validateDevOps() error {
	if cfg.DevOps.DiscordTimeout <= 0 {
		return fmt.Errorf("PITAYA_DEVOPS_DISCORD_TIMEOUT must be positive")
	}
	if cfg.production() && cfg.DevOps.DiscordWebhookURL != "" && !strings.HasPrefix(cfg.DevOps.DiscordWebhookURL, "https://discord.com/api/webhooks/") {
		return fmt.Errorf("PITAYA_DEVOPS_DISCORD_WEBHOOK_URL must start with https://discord.com/api/webhooks/")
	}
	return nil
}

func Problems(err error) []string {
	if err == nil {
		return nil
	}
	return strings.Split(err.Error(), "\n")
}

func IsPrivateHost(host string) bool {
	if address, err := netip.ParseAddr(host); err == nil {
		return address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || carrierRange.Contains(address)
	}
	if !strings.Contains(host, ".") {
		return true
	}
	return slices.ContainsFunc([]string{".local", ".lan", ".home", ".internal", ".home.arpa"}, func(suffix string) bool {
		return strings.HasSuffix(strings.ToLower(host), suffix)
	})
}

func (cfg *Config) validateStorage() error {
	if cfg.S3.Backend == "" {
		return nil
	}
	if cfg.S3.Backend == StorageDisk {
		if cfg.Deployment == DeploymentCluster {
			cfg.Warnings = append(cfg.Warnings, "PITAYA_STORAGE_BACKEND=disk with PITAYA_DEPLOYMENT=cluster needs PITAYA_STORAGE_PATH on a disk that every replica shares")
		}
		return nil
	}
	if cfg.S3.Endpoint == "" {
		return fmt.Errorf("PITAYA_STORAGE_ENDPOINT is required")
	}
	if cfg.S3.Bucket == "" {
		return fmt.Errorf("PITAYA_STORAGE_BUCKET is required")
	}
	if cfg.S3.Backend != "local" && (cfg.S3.AccessKey == "" || cfg.S3.SecretKey == "") {
		return fmt.Errorf("PITAYA_STORAGE_ACCESS_KEY and PITAYA_STORAGE_SECRET_KEY are required for remote storage")
	}
	if cfg.S3.Backend != "local" && cfg.S3.CreateBucket {
		return fmt.Errorf("remote storage bucket creation is disabled; create the bucket before deploying")
	}
	if cfg.S3.Backend == "r2" {
		if !strings.HasSuffix(cfg.S3.Endpoint, ".r2.cloudflarestorage.com") {
			return fmt.Errorf("PITAYA_STORAGE_ENDPOINT for r2 must end with .r2.cloudflarestorage.com")
		}
		if cfg.S3.Region == "" {
			cfg.S3.Region = "auto"
		}
		if cfg.S3.Region != "auto" && cfg.S3.Region != "us-east-1" {
			return fmt.Errorf("PITAYA_STORAGE_REGION for r2 must be auto or us-east-1")
		}
		if !cfg.S3.UseSSL {
			return fmt.Errorf("PITAYA_STORAGE_ENDPOINT for r2 must use https")
		}
		if cfg.S3.CreateBucket {
			return fmt.Errorf("r2 bucket creation must be disabled; create the bucket in Cloudflare first")
		}
	}
	return nil
}

const developmentDatabaseURL = "postgres://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable"

var carrierRange = netip.MustParsePrefix("100.64.0.0/10")

var knownSecrets = []string{"change-me-in-production", "dev-only-change-this-token-secret-32"}

func (cfg *Config) resolveVaultKey() error {
	secret := strings.TrimSpace(cfg.VaultKeySecret)
	if secret == "" {
		if cfg.Server.Environment == "production" {
			return fmt.Errorf("PITAYA_VAULT_KEY_SECRET is required in production")
		}
		sum := sha256.Sum256([]byte("pitaya-vault-key:" + cfg.Auth.AccessTokenSecret))
		cfg.VaultKey = sum[:]
		cfg.Warnings = append(cfg.Warnings, "PITAYA_VAULT_KEY_SECRET is unset; managed vault keys are wrapped with a key derived from PITAYA_AUTH_ACCESS_TOKEN_SECRET")
		return nil
	}
	if len(secret) < 32 {
		return fmt.Errorf("PITAYA_VAULT_KEY_SECRET must be at least 32 characters")
	}
	sum := sha256.Sum256([]byte(secret))
	cfg.VaultKey = sum[:]
	return nil
}

func (cfg *Config) validateSecret() error {
	secret := cfg.Auth.AccessTokenSecret
	weak := len(secret) < 32 || slices.Contains(knownSecrets, secret)
	if !weak {
		return nil
	}
	if cfg.Server.Environment != "production" && (cfg.UseFakeRepos || isLocalURL(cfg.Server.PublicURL)) {
		cfg.Warnings = append(cfg.Warnings, "PITAYA_AUTH_ACCESS_TOKEN_SECRET is a known or short value; generate one with `openssl rand -hex 32` before exposing this server")
		return nil
	}
	return fmt.Errorf("PITAYA_AUTH_ACCESS_TOKEN_SECRET must be at least 32 random characters and not a published default (generate one with `openssl rand -hex 32`)")
}

func (cfg *Config) validateSiteURL() error {
	if cfg.Server.SiteURL == "" {
		return nil
	}
	site, err := url.Parse(cfg.Server.SiteURL)
	if err != nil || site.Host == "" || cfg.Server.SiteURL != site.Scheme+"://"+strings.ToLower(site.Host) {
		return fmt.Errorf("PITAYA_SERVER_SITE_URL must be an origin such as https://example.com")
	}
	if site.Scheme != "https" && (site.Scheme != "http" || !isLocalURL(cfg.Server.SiteURL) || cfg.Server.Environment == "production") {
		return fmt.Errorf("PITAYA_SERVER_SITE_URL must use https")
	}
	return nil
}

func isLocalURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch parsed.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}
