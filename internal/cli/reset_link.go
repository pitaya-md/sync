package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/pitaya-md/sync/internal/account"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/postgres"
)

func resetLinkCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || !strings.Contains(args[0], "@") {
		fmt.Fprintln(stderr, "reset-link needs the email of one account")
		return exitUsage
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := postgres.NewPool(ctx, cfg.Database)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	defer pool.Close()
	link, err := account.NewService(account.Deps{
		Users:     postgres.NewUserRepository(pool),
		Tokens:    postgres.NewUserTokenRepository(pool),
		Tx:        postgres.NewTransactor(pool),
		PublicURL: cfg.Server.PublicURL,
	}).CreateResetLink(ctx, args[0])
	if errors.Is(err, domain.ErrNotFound) {
		fmt.Fprintln(stderr, "no account has this email")
		return exitCheck
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	fmt.Fprintln(stdout, link)
	return exitOK
}
