package doctor

import (
	"bytes"
	"context"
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
	"github.com/pitaya-md/sync/internal/platform/mail"
	"github.com/pitaya-md/sync/internal/platform/postgres"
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

func Checks() []Check {
	return []Check{
		checkConfig,
		checkDatabase,
		checkMigrations,
		checkStorage,
		checkPublicURL,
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

func checkPublicURL(ctx context.Context, cfg *config.Config) Result {
	base := strings.TrimRight(cfg.Server.PublicURL, "/")
	if base == "" {
		base = fmt.Sprintf("http://127.0.0.1:%d", cfg.Server.Port)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	if err != nil {
		return Result{Name: "public_url", Status: StatusFail, Detail: err.Error()}
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return Result{Name: "public_url", Status: StatusFail, Detail: err.Error(), Hint: "PITAYA_SERVER_PUBLIC_URL must reach this server's /health"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Result{Name: "public_url", Status: StatusFail, Detail: fmt.Sprintf("/health returned %d", resp.StatusCode)}
	}
	return Result{Name: "public_url", Status: StatusOK, Detail: base + "/health"}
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
