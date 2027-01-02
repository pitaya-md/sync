package cli

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/pitaya-md/sync/deploy/selfhost"
	"github.com/pitaya-md/sync/internal/platform/config"
)

const envFile = ".env"

func initCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	address := flags.String("public-url", "", "the address that the devices use")
	behindProxy := flags.Bool("behind-proxy", false, "another proxy on this computer provides HTTPS")
	update := flags.Bool("update", false, "write compose.yml and the scripts again and keep .env")
	force := flags.Bool("force", false, "replace .env and all its secrets")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		return exitUsage
	}
	if *update {
		if _, err := os.Stat(envFile); err != nil {
			fmt.Fprintln(stderr, "There is no .env in this folder. Run init --update in the folder of your server.")
			return exitUsage
		}
		return finishInit(writeServerFiles(), "Wrote compose.yml, backup.sh and restore.sh. Your .env did not change.\n", stdout, stderr)
	}
	if _, err := os.Stat(envFile); err == nil && !*force {
		fmt.Fprintln(stderr, ".env already exists, and a new one would replace its secrets. To write only the other files, use --update.")
		return exitUsage
	}
	if *address == "" {
		fmt.Fprint(stdout, "Address that your devices will use, such as https://sync.example.com or http://192.168.1.10:8080: ")
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			fmt.Fprintln(stderr, err)
			return exitUsage
		}
		*address = line
	}
	access, err := accessFor(*address, *behindProxy)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	env, err := environment(access)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	if err := writeServerFiles(); err != nil {
		return finishInit(err, "", stdout, stderr)
	}
	return finishInit(os.WriteFile(envFile, []byte(env), 0o600), access.nextSteps(), stdout, stderr)
}

func finishInit(err error, message string, stdout, stderr io.Writer) int {
	if errors.Is(err, fs.ErrPermission) {
		fmt.Fprintf(stderr, "%v\nThis folder belongs to another user. Add --user \"$(id -u):$(id -g)\" after docker run.\n", err)
		return exitCheck
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitCheck
	}
	fmt.Fprint(stdout, message)
	return exitOK
}

func writeServerFiles() error {
	return fs.WalkDir(selfhost.Files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := selfhost.Files.ReadFile(name)
		if err != nil {
			return err
		}
		return os.WriteFile(name, content, 0o644)
	})
}

type access struct {
	publicURL string
	profiles  string
	proxy     string
	listen    string
}

func accessFor(address string, behindProxy bool) (access, error) {
	address = strings.TrimRight(strings.TrimSpace(address), "/")
	public, err := url.Parse(address)
	if err != nil || public.Hostname() == "" || (public.Scheme != "http" && public.Scheme != "https") || address != public.Scheme+"://"+public.Host {
		return access{}, fmt.Errorf("the address must have only https:// or http://, the host and maybe a port, such as https://sync.example.com or http://192.168.1.10:8080")
	}
	host := public.Hostname()
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return access{}, fmt.Errorf("%s reaches only this computer; use its name or its address in your network", address)
	}
	if behindProxy {
		return access{publicURL: address, proxy: "hops:1", listen: "127.0.0.1:8080"}, nil
	}
	if public.Scheme == "http" {
		port := public.Port()
		if port == "" {
			port = "80"
		}
		return access{publicURL: address, proxy: "none", listen: "0.0.0.0:" + port}, nil
	}
	if config.IsPrivateHost(host) {
		return access{}, fmt.Errorf("nobody gives a certificate to %s; use http:// inside your network, or a domain of your own", host)
	}
	if public.Port() != "" && public.Port() != "443" {
		return access{}, fmt.Errorf("automatic HTTPS needs the ports 80 and 443; remove the port, or use --behind-proxy when another proxy provides HTTPS")
	}
	return access{publicURL: address, profiles: "https", proxy: "hops:1", listen: "127.0.0.1:0"}, nil
}

func (a access) nextSteps() string {
	lines := []string{
		"Wrote .env, compose.yml, backup.sh and restore.sh.",
		"Keep a copy of .env outside this computer: without it, Standard vaults never open again.",
		"",
	}
	if a.profiles == "https" {
		lines = append(lines, "Before you start, the domain must point to this computer, with the ports 80 and 443 open.")
	}
	return strings.Join(append(lines,
		"Start:    docker compose up -d",
		"Check:    docker compose exec sync pitaya-sync doctor",
		"Sign up:  "+a.publicURL+"/account#register",
		"",
	), "\n")
}

func environment(a access) (string, error) {
	var secrets [3]string
	for i := range secrets {
		secret, err := randomHex(32)
		if err != nil {
			return "", err
		}
		secrets[i] = secret
	}
	return strings.Join([]string{
		"# Keep a copy of this file outside this computer. Never change the secrets of a server in use.",
		"PITAYA_AUTH_ACCESS_TOKEN_SECRET=" + secrets[0],
		"PITAYA_VAULT_KEY_SECRET=" + secrets[1],
		"POSTGRES_PASSWORD=" + secrets[2],
		"",
		"# The address that the devices use, and who provides HTTPS.",
		"PITAYA_SERVER_PUBLIC_URL=" + a.publicURL,
		"PITAYA_PROXY=" + a.proxy,
		"PITAYA_LISTEN=" + a.listen,
		"COMPOSE_PROFILES=" + a.profiles,
		"",
		"# first-user: only the first account. open: anyone who reaches the server. closed: nobody.",
		"PITAYA_AUTH_REGISTRATION_MODE=first-user",
		"",
		"# The version of the server.",
		"PITAYA_IMAGE_TAG=latest",
		"",
		"# Every variable of docs/configuration.md works here. Run docker compose up -d after a change.",
		"",
	}, "\n"), nil
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
