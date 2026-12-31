package main

import (
	"os"

	"github.com/pitaya-md/sync/internal/cli"
	"github.com/rs/zerolog"
)

func main() {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
