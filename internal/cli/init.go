package cli

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

func initCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	publicURL := ""
	force := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--force":
			force = true
		case "--public-url":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "--public-url needs a value")
				return exitUsage
			}
			i++
			publicURL = args[i]
		default:
			fmt.Fprintf(stderr, "unknown init flag %q\n", args[i])
			return exitUsage
		}
	}
	if publicURL == "" {
		fmt.Fprint(stdout, "Public URL: ")
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			fmt.Fprintln(stderr, "public URL is required")
			return exitUsage
		}
		publicURL = strings.TrimSpace(line)
	}
	if publicURL == "" {
		fmt.Fprintln(stderr, "public URL is required")
		return exitUsage
	}
	if _, err := os.Stat(".env"); err == nil && !force {
		fmt.Fprintln(stderr, ".env already exists; pass --force to overwrite")
		return exitUsage
	}
	token, err := randomHex(32)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	vaultKey, err := randomHex(32)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	dbPassword, err := randomHex(16)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	accessKey, err := randomHex(12)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	secretKey, err := randomHex(24)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	contents := strings.Join([]string{
		"PITAYA_IMAGE_TAG=latest",
		"PITAYA_SERVER_PUBLIC_URL=" + publicURL,
		"PITAYA_AUTH_ACCESS_TOKEN_SECRET=" + token,
		"PITAYA_VAULT_KEY_SECRET=" + vaultKey,
		"POSTGRES_PASSWORD=" + dbPassword,
		"PITAYA_DATABASE_URL=postgres://pitaya:" + dbPassword + "@postgres:5432/pitaya_sync?sslmode=disable",
		"PITAYA_STORAGE_ACCESS_KEY=" + accessKey,
		"PITAYA_STORAGE_SECRET_KEY=" + secretKey,
		"",
	}, "\n")
	if err := os.WriteFile(".env", []byte(contents), 0o600); err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	fmt.Fprintln(stdout, "wrote .env")
	return exitOK
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
