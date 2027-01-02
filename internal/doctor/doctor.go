package doctor

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/platform/blobs"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/disk"
	"github.com/pitaya-md/sync/internal/platform/feature"
	"github.com/pitaya-md/sync/internal/platform/mail"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/pitaya-md/sync/internal/platform/vaultkey"
)

const (
	StatusOK   = "ok"
	StatusWarn = "warn"
	StatusFail = "fail"
)

type Result struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

type Check func(ctx context.Context, cfg *config.Config) Result

func Checks(version string) []Check {
	return []Check{
		checkConfig,
		checkDatabase,
		checkMigrations,
		checkVaultKey,
		checkStorage,
		checkFreeSpace,
		publicURLCheck(version),
		checkMail,
		checkExposure,
	}
}

func Run(ctx context.Context, cfg *config.Config, checks []Check) []Result {
	results := make([]Result, 0, len(checks))
	for _, check := range checks {
		results = append(results, check(ctx, cfg))
	}
	return results
}

func Failed(results []Result) bool {
	for _, result := range results {
		if result.Status == StatusFail {
			return true
		}
	}
	return false
}

func checkConfig(_ context.Context, cfg *config.Config) Result {
	if len(cfg.Warnings) > 0 {
		return Result{Name: "config", Status: StatusWarn, Detail: strings.Join(cfg.Warnings, "; ")}
	}
	return Result{Name: "config", Status: StatusOK, Detail: fmt.Sprintf("deployment %s, protection %s", cfg.Deployment, cfg.Protection.Level)}
}

func checkDatabase(ctx context.Context, cfg *config.Config) Result {
	pool, err := postgres.NewPool(ctx, cfg.Database)
	if err != nil {
		return Result{Name: "database", Status: StatusFail, Detail: err.Error(), Hint: "check PITAYA_DATABASE_URL and that PostgreSQL accepts connections"}
	}
	pool.Close()
	return Result{Name: "database", Status: StatusOK, Detail: "connected"}
}

func checkMigrations(_ context.Context, cfg *config.Config) Result {
	latest, err := postgres.LatestMigration()
	if err != nil {
		return Result{Name: "migrations", Status: StatusFail, Detail: err.Error()}
	}
	version, dirty, err := postgres.MigrationVersion(cfg.Database)
	if err != nil {
		return Result{Name: "migrations", Status: StatusFail, Detail: err.Error(), Hint: "run pitaya-sync migrate up"}
	}
	if dirty {
		return Result{Name: "migrations", Status: StatusFail, Detail: fmt.Sprintf("version %d is dirty", version), Hint: "repair the failed migration, then run pitaya-sync migrate up"}
	}
	if version > latest {
		return Result{Name: "migrations", Status: StatusFail, Detail: fmt.Sprintf("database is at %d, this version knows up to %d", version, latest), Hint: "a newer version of the server already changed this database; go back to that version"}
	}
	if version != latest {
		return Result{Name: "migrations", Status: StatusFail, Detail: fmt.Sprintf("database is at %d, binary expects %d", version, latest), Hint: "run pitaya-sync migrate up"}
	}
	return Result{Name: "migrations", Status: StatusOK, Detail: fmt.Sprintf("version %d", version)}
}

func checkStorage(ctx context.Context, cfg *config.Config) Result {
	storage, err := blobs.Open(ctx, cfg.S3)
	if err != nil {
		return Result{Name: "storage", Status: StatusFail, Detail: err.Error(), Hint: storageHint(cfg.S3, "check the bucket, endpoint and storage credentials")}
	}
	if err := storage.Check(ctx); err != nil {
		return Result{Name: "storage", Status: StatusFail, Detail: err.Error(), Hint: storageHint(cfg.S3, "create the bucket before starting the server")}
	}
	key := "_doctor/" + uuid.NewString()
	payload := []byte("pitaya-doctor")
	if _, err := storage.Upload(ctx, key, bytes.NewReader(payload), int64(len(payload)), "application/octet-stream"); err != nil {
		return Result{Name: "storage", Status: StatusFail, Detail: err.Error(), Hint: storageHint(cfg.S3, "the credentials must be able to write objects")}
	}
	defer storage.Delete(context.Background(), key)
	body, err := storage.Download(ctx, key)
	if err != nil {
		return Result{Name: "storage", Status: StatusFail, Detail: err.Error(), Hint: storageHint(cfg.S3, "the credentials must be able to read objects")}
	}
	got, readErr := io.ReadAll(body)
	body.Close()
	if readErr != nil {
		return Result{Name: "storage", Status: StatusFail, Detail: readErr.Error()}
	}
	if !bytes.Equal(got, payload) {
		return Result{Name: "storage", Status: StatusFail, Detail: "temporary object did not round-trip"}
	}
	if err := storage.Delete(ctx, key); err != nil {
		return Result{Name: "storage", Status: StatusFail, Detail: err.Error(), Hint: storageHint(cfg.S3, "the credentials must be able to delete objects")}
	}
	return Result{Name: "storage", Status: StatusOK, Detail: storageName(cfg.S3) + " accepted a temporary object"}
}

func storageName(cfg config.S3Config) string {
	if cfg.Backend == config.StorageDisk {
		return "folder " + cfg.Path
	}
	return "bucket " + cfg.Bucket
}

func storageHint(cfg config.S3Config, remote string) string {
	if cfg.Backend == config.StorageDisk {
		return "PITAYA_STORAGE_PATH must be a folder that the server can read and write"
	}
	return remote
}

func checkVaultKey(ctx context.Context, cfg *config.Config) Result {
	pool, err := postgres.NewPool(ctx, cfg.Database)
	if err != nil {
		return Result{Name: "vault_key", Status: StatusFail, Detail: "not checked without the database"}
	}
	defer pool.Close()
	sealed, err := postgres.NewVaultRepository(pool).ListManagedKeys(ctx)
	if err != nil {
		return Result{Name: "vault_key", Status: StatusFail, Detail: err.Error()}
	}
	return vaultKeyResult(cfg.VaultKey, sealed)
}

func vaultKeyResult(secret []byte, sealed [][]byte) Result {
	closed := 0
	for _, key := range sealed {
		if _, err := vaultkey.Open(secret, key); err != nil {
			closed++
		}
	}
	if closed > 0 {
		return Result{
			Name:   "vault_key",
			Status: StatusFail,
			Detail: fmt.Sprintf("%d of %d Standard vaults do not open", closed, len(sealed)),
			Hint:   "PITAYA_VAULT_KEY_SECRET is not the one these vaults were created with; put back the one from your backup",
		}
	}
	return Result{Name: "vault_key", Status: StatusOK, Detail: fmt.Sprintf("opens all %d Standard vaults", len(sealed))}
}

const lowSpace = 1 << 30

func checkFreeSpace(_ context.Context, cfg *config.Config) Result {
	if cfg.S3.Backend != config.StorageDisk {
		return Result{Name: "space", Status: StatusOK, Detail: "files are not on this disk"}
	}
	free, err := disk.Free(cfg.S3.Path)
	if err != nil {
		return Result{Name: "space", Status: StatusWarn, Detail: err.Error()}
	}
	detail := fmt.Sprintf("%.1f GiB free for files", float64(free)/(1<<30))
	if free < lowSpace {
		return Result{Name: "space", Status: StatusWarn, Detail: detail, Hint: "sync stops when the disk is full"}
	}
	return Result{Name: "space", Status: StatusOK, Detail: detail}
}

func publicURLCheck(version string) Check {
	return func(ctx context.Context, cfg *config.Config) Result {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		address := cfg.Server.PublicURL + "/meta/v1/capabilities"
		fail := func(detail, hint string) Result {
			return Result{Name: "public_url", Status: StatusFail, Detail: detail, Hint: hint}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return fail(err.Error(), "check PITAYA_SERVER_PUBLIC_URL")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return fail(err.Error(), connectionHint(err))
		}
		defer resp.Body.Close()
		var answer struct {
			Product string `json:"product"`
			Version string `json:"version"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&answer); err != nil || answer.Product != feature.Product {
			return fail(fmt.Sprintf("%s answered %d, but it is not a Pitaya sync server", cfg.Server.PublicURL, resp.StatusCode), "point the domain and the proxy to this server")
		}
		if answer.Version != version {
			return fail(fmt.Sprintf("%s runs version %s and this server is %s", cfg.Server.PublicURL, answer.Version, version), "point the domain and the proxy to this server")
		}
		return Result{Name: "public_url", Status: StatusOK, Detail: cfg.Server.PublicURL}
	}
}

func connectionHint(err error) string {
	var dns *net.DNSError
	var certificate *tls.CertificateVerificationError
	switch {
	case errors.As(err, &dns):
		return "the name has no address yet; create its DNS record with the address of this server"
	case errors.As(err, &certificate):
		return "the certificate is not accepted, so the app refuses it too; look at the log of the proxy"
	case errors.Is(err, context.DeadlineExceeded):
		return "nothing answered; open the port in the firewall and the router. Some routers do not let a server reach its own public address, so also open this address in another device"
	default:
		return "nothing accepts connections there; check the proxy, the port and the firewall"
	}
}

func checkMail(ctx context.Context, cfg *config.Config) Result {
	switch cfg.Mail.Driver {
	case "none":
		return Result{Name: "mail", Status: StatusOK, Detail: "mail is disabled"}
	case "log":
		return Result{Name: "mail", Status: StatusOK, Detail: "log driver does not send mail"}
	case "smtp":
		err := mail.ProbeSMTP(ctx, mail.SMTPConfig{
			Host: cfg.Mail.Host, Port: cfg.Mail.Port, Username: cfg.Mail.Username,
			Password: cfg.Mail.Password, From: cfg.Mail.From, TLSMode: cfg.Mail.TLSMode, Timeout: cfg.Mail.Timeout,
		})
		if err != nil {
			return Result{Name: "mail", Status: StatusFail, Detail: err.Error(), Hint: "check PITAYA_MAIL_HOST, port, TLS mode and credentials"}
		}
		return Result{Name: "mail", Status: StatusOK, Detail: "smtp accepted a connection"}
	case "resend":
		err := mail.ProbeResend(ctx, mail.ResendConfig{APIKey: cfg.Mail.ResendAPIKey, URL: cfg.Mail.ResendURL, Timeout: cfg.Mail.Timeout})
		if err != nil {
			return Result{Name: "mail", Status: StatusFail, Detail: err.Error(), Hint: "check PITAYA_MAIL_RESEND_API_KEY and outbound HTTPS"}
		}
		return Result{Name: "mail", Status: StatusOK, Detail: "resend accepted a connection"}
	default:
		return Result{Name: "mail", Status: StatusFail, Detail: "unknown mail driver " + cfg.Mail.Driver}
	}
}

func checkExposure(_ context.Context, cfg *config.Config) Result {
	host := publicHost(cfg.Server.PublicURL)
	public := host != "" && host != "localhost" && host != "127.0.0.1" && host != "::1"
	if !public {
		return Result{Name: "exposure", Status: StatusOK, Detail: "public URL is local"}
	}
	var notes []string
	if cfg.Auth.RegistrationMode == "open" {
		notes = append(notes, "registration is open")
	}
	if cfg.Protection.Level == config.ProtectionOff {
		notes = append(notes, "protection is off")
	}
	if len(notes) == 0 {
		return Result{Name: "exposure", Status: StatusOK, Detail: "registration and protection fit a public URL"}
	}
	return Result{
		Name:   "exposure",
		Status: StatusWarn,
		Detail: strings.Join(notes, "; "),
		Hint:   "for a public URL use PITAYA_AUTH_REGISTRATION_MODE=first-user or closed, and PITAYA_PROTECTION=standard or strict",
	}
}

func publicHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := parsed.Hostname()
	if host == "" {
		host, _, _ = net.SplitHostPort(raw)
	}
	return strings.ToLower(host)
}
