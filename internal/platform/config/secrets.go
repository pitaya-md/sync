package config

import (
	"fmt"
	"os"
	"strings"
)

var fileBackedSecrets = []string{
	"PITAYA_AUTH_ACCESS_TOKEN_SECRET",
	"PITAYA_VAULT_KEY_SECRET",
	"PITAYA_DATABASE_URL",
	"PITAYA_STORAGE_ACCESS_KEY",
	"PITAYA_STORAGE_SECRET_KEY",
	"PITAYA_MAIL_PASSWORD",
	"PITAYA_MAIL_RESEND_API_KEY",
	"PITAYA_GITHUB_CLIENT_SECRET",
	"PITAYA_SUBSCRIPTION_STRIPE_SECRET_KEY",
	"PITAYA_SUBSCRIPTION_STRIPE_WEBHOOK_SECRET",
}

func expandSecretFiles(lookup func(string) (string, bool), setenv func(string, string) error) error {
	for _, name := range fileBackedSecrets {
		path, hasFile := lookup(name + "_FILE")
		if !hasFile || strings.TrimSpace(path) == "" {
			continue
		}
		if value, hasValue := lookup(name); hasValue && value != "" {
			return fmt.Errorf("%s and %s_FILE are both set; keep only one", name, name)
		}
		data, err := os.ReadFile(strings.TrimSpace(path))
		if err != nil {
			return fmt.Errorf("reading %s_FILE: %w", name, err)
		}
		value := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		if value == "" {
			return fmt.Errorf("%s_FILE %q is empty", name, path)
		}
		if err := setenv(name, value); err != nil {
			return fmt.Errorf("setting %s from %s_FILE: %w", name, name, err)
		}
	}
	return nil
}
