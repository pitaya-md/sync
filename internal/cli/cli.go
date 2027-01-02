package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/doctor"
	"github.com/pitaya-md/sync/internal/platform/blobs"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/pitaya-md/sync/internal/server"
	"github.com/pitaya-md/sync/internal/vaultcheck"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const (
	exitOK    = 0
	exitCheck = 1
	exitUsage = 2
)

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return serve(stderr)
	}
	switch args[0] {
	case "serve":
		return serve(stderr)
	case "migrate":
		return migrate(args[1:], stderr)
	case "config":
		return configCommand(args[1:], stdout, stderr)
	case "doctor":
		return doctorCommand(args[1:], stdout, stderr)
	case "init":
		return initCommand(args[1:], os.Stdin, stdout, stderr)
	case "healthcheck":
		return healthcheck(stderr)
	case "vault-check":
		return vaultCheckCommand(args[1:], stdout, stderr)
	case "reset-link":
		return resetLinkCommand(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return exitOK
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s", args[0], usage)
		return exitUsage
	}
}

const usage = `pitaya-sync [serve|migrate|init|config|doctor|healthcheck|vault-check|reset-link]

  serve                 run the server (default)
  migrate up|down|version
  init [--public-url URL] [--behind-proxy] [--force]
                        write .env, compose.yml and the backup scripts in this folder
  init --update         write them again and keep .env
  config [--json] [--check]
  doctor [--json]
  healthcheck           exit 0 when local /ready returns 200
  vault-check <vault-id> [--json]
                        check vault metadata and current snapshot blobs
  reset-link <email>    print a link that chooses a new password, for 1 hour and one use
`

func serve(stderr io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		writeProblems(stderr, err)
		return exitUsage
	}
	configureLogger(cfg)
	for _, warning := range cfg.Warnings {
		log.Warn().Msg(warning)
	}
	log.Info().Fields(cfg.Summary()).Msg("configuration")
	if err := server.Run(cfg); err != nil {
		log.Error().Err(err).Msg("server failed")
		return exitCheck
	}
	return exitOK
}

func configureLogger(cfg *config.Config) {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	level, err := zerolog.ParseLevel(cfg.LogLevel)
	if err != nil {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)
	if cfg.Server.Environment == "production" {
		log.Logger = zerolog.New(os.Stderr).With().Timestamp().Logger()
		return
	}
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
}

func migrate(args []string, stderr io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	if err := postgres.RunMigrationCommand(cfg.Database, args); err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	return exitOK
}

func configCommand(args []string, stdout, stderr io.Writer) int {
	asJSON := false
	check := false
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		case "--check":
			check = true
		default:
			fmt.Fprintf(stderr, "unknown config flag %q\n", arg)
			return exitUsage
		}
	}
	_, settings, err := config.LoadWithSources()
	if err != nil {
		if check && !asJSON {
			fmt.Fprintln(stdout, err)
		} else {
			fmt.Fprintln(stderr, err)
		}
		return exitUsage
	}
	if check {
		if asJSON {
			_ = json.NewEncoder(stdout).Encode(map[string]string{"status": "ok"})
		} else {
			fmt.Fprintln(stdout, "ok")
		}
		return exitOK
	}
	if asJSON {
		if err := json.NewEncoder(stdout).Encode(settings); err != nil {
			fmt.Fprintln(stderr, err)
			return exitCheck
		}
		return exitOK
	}
	for _, setting := range settings {
		fmt.Fprintf(stdout, "%s=%s (%s)\n", setting.Name, setting.Value, setting.Source)
	}
	return exitOK
}

func doctorCommand(args []string, stdout, stderr io.Writer) int {
	asJSON := false
	for _, arg := range args {
		if arg != "--json" {
			fmt.Fprintf(stderr, "unknown doctor flag %q\n", arg)
			return exitUsage
		}
		asJSON = true
	}
	results := diagnose()
	if asJSON {
		if err := json.NewEncoder(stdout).Encode(results); err != nil {
			fmt.Fprintln(stderr, err)
			return exitCheck
		}
	} else {
		for _, result := range results {
			line := result.Status + " " + result.Name + ": " + result.Detail
			if result.Hint != "" {
				line += " (" + result.Hint + ")"
			}
			fmt.Fprintln(stdout, line)
		}
	}
	if doctor.Failed(results) {
		return exitCheck
	}
	return exitOK
}

func diagnose() []doctor.Result {
	cfg, err := config.Load()
	if err != nil {
		var results []doctor.Result
		for _, problem := range config.Problems(err) {
			results = append(results, doctor.Result{Name: "config", Status: doctor.StatusFail, Detail: problem})
		}
		return results
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return doctor.Run(ctx, cfg, doctor.Checks(server.Version))
}

func writeProblems(stderr io.Writer, err error) {
	fmt.Fprintln(stderr, "The server did not start, because its configuration has problems:")
	for _, problem := range config.Problems(err) {
		fmt.Fprintln(stderr, "- "+problem)
	}
}

func vaultCheckCommand(args []string, stdout, stderr io.Writer) int {
	asJSON := false
	vaultRaw := ""
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		default:
			if vaultRaw != "" || len(arg) > 0 && arg[0] == '-' {
				fmt.Fprintf(stderr, "unknown vault-check flag %q\n", arg)
				return exitUsage
			}
			vaultRaw = arg
		}
	}
	if vaultRaw == "" {
		fmt.Fprintln(stderr, "vault-check needs a vault id")
		return exitUsage
	}
	vaultID, err := uuid.Parse(vaultRaw)
	if err != nil {
		fmt.Fprintln(stderr, "invalid vault id")
		return exitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := postgres.NewPool(ctx, cfg.Database)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	defer pool.Close()
	storage, err := blobs.Open(ctx, cfg.S3)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	results := (&vaultcheck.Checker{
		Vaults:    postgres.NewVaultRepository(pool),
		Latest:    postgres.NewFileLatestRepository(pool),
		Snapshots: postgres.NewFileSnapshotRepository(pool),
		Blobs:     storage,
	}).Run(ctx, vaultID)
	if asJSON {
		if err := json.NewEncoder(stdout).Encode(results); err != nil {
			fmt.Fprintln(stderr, err)
			return exitCheck
		}
	} else {
		for _, result := range results {
			line := result.Status + " " + result.Name + ": " + result.Detail
			if result.Hint != "" {
				line += " (" + result.Hint + ")"
			}
			fmt.Fprintln(stdout, line)
		}
	}
	if vaultcheck.Failed(results) {
		return exitCheck
	}
	return exitOK
}

func healthcheck(stderr io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/ready", cfg.Server.Port)
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stderr, "ready returned %d\n", resp.StatusCode)
		return exitCheck
	}
	return exitOK
}
