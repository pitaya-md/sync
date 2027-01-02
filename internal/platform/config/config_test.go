package config

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func clearStorageEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"PITAYA_STORAGE_BACKEND",
		"PITAYA_STORAGE_ENDPOINT",
		"PITAYA_STORAGE_ACCESS_KEY",
		"PITAYA_STORAGE_SECRET_KEY",
		"PITAYA_STORAGE_BUCKET",
		"PITAYA_STORAGE_REGION",
		"PITAYA_SERVER_ENV",
		"PITAYA_SERVER_PUBLIC_URL",
		"PITAYA_AUTH_ACCESS_TOKEN_SECRET",
		"PITAYA_VAULT_KEY_SECRET",
		"PITAYA_AUTH_REGISTRATION_MODE",
		"PITAYA_USE_FAKE_REPOS",
		"PITAYA_CORS_ALLOWED_ORIGINS",
		"PITAYA_CORS_ALLOW_CREDENTIALS",
		"PITAYA_DATABASE_URL",
		"PITAYA_SUBSCRIPTION_ENABLED",
		"PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY",
		"PITAYA_SUBSCRIPTION_STRIPE_PRICE_ID",
		"PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET",
		"PITAYA_SUBSCRIPTION_CACHE_TTL",
		"PITAYA_SUBSCRIPTION_RENEWAL_GRACE",
		"PITAYA_DEVOPS_DISCORD_WEBHOOK_URL",
		"PITAYA_DEVOPS_DISCORD_USERNAME",
		"PITAYA_DEVOPS_DISCORD_TIMEOUT",
	}
	for _, key := range keys {
		value, ok := os.LookupEnv(key)
		require.NoError(t, os.Unsetenv(key))
		t.Cleanup(func() {
			if ok {
				require.NoError(t, os.Setenv(key, value))
				return
			}
			require.NoError(t, os.Unsetenv(key))
		})
	}
}

func TestLoadUsesLocalStorageByDefault(t *testing.T) {
	clearStorageEnv(t)

	cfg, err := Load()

	require.NoError(t, err)
	require.Equal(t, "local", cfg.S3.Backend)
	require.Equal(t, "localhost:9000", cfg.S3.Endpoint)
	require.Equal(t, "minioadmin", cfg.S3.AccessKey)
	require.Equal(t, "minioadmin", cfg.S3.SecretKey)
	require.Equal(t, "pitaya-snapshots", cfg.S3.Bucket)
	require.Equal(t, "us-east-1", cfg.S3.Region)
	require.False(t, cfg.S3.UseSSL)
	require.True(t, cfg.S3.CreateBucket)
	require.Equal(t, "open", cfg.Auth.RegistrationMode)
	require.Empty(t, cfg.DevOps.DiscordWebhookURL)
	require.Equal(t, "Pitaya DevOps", cfg.DevOps.DiscordUsername)
	require.Equal(t, 5*time.Second, cfg.DevOps.DiscordTimeout)
}

func TestLoadUsesLocalStorageEndpointOverride(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_STORAGE_BACKEND", "local")
	t.Setenv("PITAYA_STORAGE_ENDPOINT", "http://minio:9000")

	cfg, err := Load()

	require.NoError(t, err)
	require.Equal(t, "local", cfg.S3.Backend)
	require.Equal(t, "minio:9000", cfg.S3.Endpoint)
	require.False(t, cfg.S3.UseSSL)
	require.True(t, cfg.S3.CreateBucket)
}

func TestLoadUsesRemoteR2Storage(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_STORAGE_BACKEND", "r2")
	t.Setenv("PITAYA_STORAGE_ENDPOINT", "https://account-id.r2.cloudflarestorage.com")
	t.Setenv("PITAYA_STORAGE_ACCESS_KEY", "access")
	t.Setenv("PITAYA_STORAGE_SECRET_KEY", "secret")

	cfg, err := Load()

	require.NoError(t, err)
	require.Equal(t, "r2", cfg.S3.Backend)
	require.Equal(t, "account-id.r2.cloudflarestorage.com", cfg.S3.Endpoint)
	require.Equal(t, "auto", cfg.S3.Region)
	require.True(t, cfg.S3.UseSSL)
	require.False(t, cfg.S3.CreateBucket)
}

func TestLoadUsesRemoteS3Storage(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_STORAGE_BACKEND", "s3")
	t.Setenv("PITAYA_STORAGE_ENDPOINT", "https://s3.example.com")
	t.Setenv("PITAYA_STORAGE_ACCESS_KEY", "access")
	t.Setenv("PITAYA_STORAGE_SECRET_KEY", "secret")
	t.Setenv("PITAYA_STORAGE_REGION", "sa-east-1")

	cfg, err := Load()

	require.NoError(t, err)
	require.Equal(t, "s3", cfg.S3.Backend)
	require.Equal(t, "s3.example.com", cfg.S3.Endpoint)
	require.Equal(t, "sa-east-1", cfg.S3.Region)
	require.True(t, cfg.S3.UseSSL)
	require.False(t, cfg.S3.CreateBucket)
}

func TestMailDependentFeaturesFollowMailDriver(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_MAIL_DRIVER", "none")
	t.Setenv("PITAYA_FEATURE_EMAIL_VERIFICATION", "")
	t.Setenv("PITAYA_FEATURE_PASSWORD_RESET", "")

	cfg, err := Load()
	require.NoError(t, err)
	require.False(t, cfg.Feature.EmailVerification)
	require.False(t, cfg.Feature.PasswordReset)

	t.Setenv("PITAYA_FEATURE_PASSWORD_RESET", "true")
	_, err = Load()
	require.ErrorContains(t, err, "PITAYA_FEATURE_PASSWORD_RESET requires PITAYA_MAIL_DRIVER")

	t.Setenv("PITAYA_MAIL_DRIVER", "log")
	t.Setenv("PITAYA_FEATURE_PASSWORD_RESET", "false")
	cfg, err = Load()
	require.NoError(t, err)
	require.True(t, cfg.Feature.EmailVerification)
	require.False(t, cfg.Feature.PasswordReset)
}

func TestLoadRejectsUnknownStorageBackend(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_STORAGE_BACKEND", "archive")

	cfg, err := Load()

	require.Nil(t, cfg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported storage backend")
}

func TestLoadRejectsRemoteWithoutEndpoint(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_STORAGE_BACKEND", "r2")
	t.Setenv("PITAYA_STORAGE_ACCESS_KEY", "access")
	t.Setenv("PITAYA_STORAGE_SECRET_KEY", "secret")

	cfg, err := Load()

	require.Nil(t, cfg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "PITAYA_STORAGE_ENDPOINT is required")
}

func TestLoadAppliesProductionPolicyValidation(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")

	cfg, err := Load()

	require.Nil(t, cfg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "PITAYA_AUTH_ACCESS_TOKEN_SECRET")
}

func TestLoadRejectsKnownSecretOnPublicServerOutsideProduction(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "dev-only-change-this-token-secret-32")

	_, err := Load()

	require.Error(t, err)
}

func TestLoadWarnsAboutKnownSecretOnLocalhost(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "dev-only-change-this-token-secret-32")

	cfg, err := Load()

	require.NoError(t, err)
	require.NotEmpty(t, cfg.Warnings)
}

func TestLoadRejectsCredentialedWildcardCORS(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_CORS_ALLOW_CREDENTIALS", "true")

	_, err := Load()

	require.Error(t, err)
}

func TestLoadAcceptsValidProductionPolicy(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "replace-with-at-least-32-random-characters")
	t.Setenv("PITAYA_AUTH_REGISTRATION_MODE", "first-user")
	t.Setenv("PITAYA_DATABASE_URL", "postgres://pitaya:secret@postgres:5432/pitaya_sync?sslmode=disable")
	t.Setenv("PITAYA_VAULT_KEY_SECRET", "replace-with-at-least-32-vault-key-chars")

	cfg, err := Load()

	require.NoError(t, err)
	require.NotNil(t, cfg)
	require.Equal(t, "production", cfg.Server.Environment)
	require.Equal(t, "first-user", cfg.Auth.RegistrationMode)
}

func TestLoadAcceptsProductionDiscordDevOpsWebhook(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "replace-with-at-least-32-random-characters")
	t.Setenv("PITAYA_AUTH_REGISTRATION_MODE", "first-user")
	t.Setenv("PITAYA_DATABASE_URL", "postgres://pitaya:secret@postgres:5432/pitaya_sync?sslmode=disable")
	t.Setenv("PITAYA_VAULT_KEY_SECRET", "replace-with-at-least-32-vault-key-chars")
	t.Setenv("PITAYA_DEVOPS_DISCORD_WEBHOOK_URL", "https://discord.com/api/webhooks/123/token")

	cfg, err := Load()

	require.NoError(t, err)
	require.Equal(t, "https://discord.com/api/webhooks/123/token", cfg.DevOps.DiscordWebhookURL)
}

func TestLoadRejectsProductionDiscordDevOpsWebhookOutsideDiscord(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "replace-with-at-least-32-random-characters")
	t.Setenv("PITAYA_AUTH_REGISTRATION_MODE", "first-user")
	t.Setenv("PITAYA_DATABASE_URL", "postgres://pitaya:secret@postgres:5432/pitaya_sync?sslmode=disable")
	t.Setenv("PITAYA_VAULT_KEY_SECRET", "replace-with-at-least-32-vault-key-chars")
	t.Setenv("PITAYA_DEVOPS_DISCORD_WEBHOOK_URL", "https://example.com/webhook")

	cfg, err := Load()

	require.Nil(t, cfg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "PITAYA_DEVOPS_DISCORD_WEBHOOK_URL")
}

func TestLoadRejectsProductionSubscriptionWithoutSecrets(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "replace-with-at-least-32-random-characters")
	t.Setenv("PITAYA_AUTH_REGISTRATION_MODE", "first-user")
	t.Setenv("PITAYA_DATABASE_URL", "postgres://pitaya:secret@postgres:5432/pitaya_sync?sslmode=disable")
	t.Setenv("PITAYA_VAULT_KEY_SECRET", "replace-with-at-least-32-vault-key-chars")
	t.Setenv("PITAYA_SUBSCRIPTION_ENABLED", "true")

	cfg, err := Load()

	require.Nil(t, cfg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY")
}

func TestLoadAcceptsProductionSubscriptionSecrets(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "replace-with-at-least-32-random-characters")
	t.Setenv("PITAYA_AUTH_REGISTRATION_MODE", "first-user")
	t.Setenv("PITAYA_DATABASE_URL", "postgres://pitaya:secret@postgres:5432/pitaya_sync?sslmode=disable")
	t.Setenv("PITAYA_VAULT_KEY_SECRET", "replace-with-at-least-32-vault-key-chars")
	t.Setenv("PITAYA_SUBSCRIPTION_ENABLED", "true")
	t.Setenv("PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY", "sk_test_123")
	t.Setenv("PITAYA_SUBSCRIPTION_STRIPE_PRICE_ID", "price_123")
	t.Setenv("PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET", "whsec_123")
	t.Setenv("PITAYA_SERVER_SITE_URL", "")

	_, err := Load()
	require.ErrorContains(t, err, "PITAYA_SERVER_SITE_URL")

	t.Setenv("PITAYA_SERVER_SITE_URL", "https://example.com")
	cfg, err := Load()

	require.NoError(t, err)
	require.True(t, cfg.Subscription.Enabled)
	require.Equal(t, "sk_test_123", cfg.Subscription.StripeSecretKey)
	require.Equal(t, "price_123", cfg.Subscription.StripePriceID)
	require.Equal(t, "whsec_123", cfg.Subscription.StripeWebhookSecret)
	require.Equal(t, time.Minute, cfg.Subscription.CacheTTL)
}

func TestLoadRejectsUnknownRegistrationMode(t *testing.T) {
	clearStorageEnv(t)
	t.Setenv("PITAYA_AUTH_REGISTRATION_MODE", "invite-only")

	cfg, err := Load()

	require.Nil(t, cfg)
	require.Error(t, err)
	require.Contains(t, err.Error(), "PITAYA_AUTH_REGISTRATION_MODE")
}

func TestSiteURLMustBeASecureOrigin(t *testing.T) {
	t.Setenv("PITAYA_USE_FAKE_REPOS", "true")
	for address, valid := range map[string]bool{
		"": true, "https://example.com": true, "https://example.com/": true, "http://localhost:4321": true,
		"http://example.com": false, "https://example.com/blog": false, "https://a@example.com": false, "example.com": false, "*": false,
	} {
		t.Setenv("PITAYA_SERVER_SITE_URL", address)
		_, err := Load()
		assert.Equal(t, valid, err == nil, "%q: %v", address, err)
	}
}

func TestGitHubNeedsTheSecretAndTheWebsite(t *testing.T) {
	for _, tc := range []struct {
		id, secret, site string
		valid            bool
	}{
		{"", "", "", true}, {"id", "secret", "https://example.com", true},
		{"id", "", "https://example.com", false}, {"", "secret", "https://example.com", false}, {"id", "secret", "", false},
	} {
		t.Setenv("PITAYA_GITHUB_CLIENT_ID", tc.id)
		t.Setenv("PITAYA_GITHUB_CLIENT_SECRET", tc.secret)
		t.Setenv("PITAYA_SERVER_SITE_URL", tc.site)
		_, err := Load()
		assert.Equal(t, tc.valid, err == nil, "%+v: %v", tc, err)
	}
}

func TestDiskStorageNeedsOnlyAFolder(t *testing.T) {
	t.Setenv("PITAYA_STORAGE_BACKEND", "disk")
	_, err := Load()
	require.ErrorContains(t, err, "PITAYA_STORAGE_PATH")

	t.Setenv("PITAYA_STORAGE_PATH", "/var/lib/pitaya")
	cfg, err := Load()
	require.NoError(t, err)
	require.Equal(t, S3Config{Backend: "disk", Path: "/var/lib/pitaya"}, cfg.S3)
}

func TestEveryProblemIsToldAtOnce(t *testing.T) {
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "sync.example.com")
	t.Setenv("PITAYA_STORAGE_BACKEND", "disk")
	t.Setenv("PITAYA_AUTH_REGISTRATION_MODE", "family")
	_, err := Load()
	require.Len(t, Problems(err), 6)
	for _, name := range []string{
		"PITAYA_SERVER_PUBLIC_URL", "PITAYA_STORAGE_PATH", "PITAYA_DATABASE_URL",
		"PITAYA_AUTH_ACCESS_TOKEN_SECRET", "PITAYA_VAULT_KEY_SECRET", "PITAYA_AUTH_REGISTRATION_MODE",
	} {
		require.ErrorContains(t, err, name)
	}
}

func TestPublicAddressWarnings(t *testing.T) {
	for _, tt := range []struct {
		url, proxy string
		warnings   int
	}{
		{"https://sync.example.com", "hops:1", 0},
		{"https://sync.example.com", "none", 1},
		{"https://sync.example.com/notes", "hops:1", 1},
		{"http://sync.example.com", "none", 1},
		{"http://192.168.1.10:8080", "none", 0},
		{"http://100.101.102.103:8080", "none", 0},
		{"http://server.local:8080", "none", 0},
	} {
		t.Run(tt.url+" "+tt.proxy, func(t *testing.T) {
			t.Setenv("PITAYA_SERVER_ENV", "production")
			t.Setenv("PITAYA_DATABASE_URL", "postgres://pitaya:secret@postgres:5432/pitaya_sync")
			t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "test-secret-that-is-at-least-32-characters")
			t.Setenv("PITAYA_VAULT_KEY_SECRET", "test-vault-key-that-is-at-least-32-characters")
			t.Setenv("PITAYA_SERVER_PUBLIC_URL", tt.url)
			t.Setenv("PITAYA_PROXY", tt.proxy)
			cfg, err := Load()
			require.NoError(t, err)
			require.Len(t, cfg.Warnings, tt.warnings)
		})
	}
}
