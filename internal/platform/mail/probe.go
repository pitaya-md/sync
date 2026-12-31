package mail

import (
	"context"
	"fmt"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

const defaultProbeTimeout = 15 * time.Second

func ProbeSMTP(ctx context.Context, cfg SMTPConfig) error {
	mailer := &SMTPMailer{cfg: cfg}
	if mailer.cfg.Timeout <= 0 {
		mailer.cfg.Timeout = defaultProbeTimeout
	}
	client, err := mailer.dial(ctx)
	if err != nil {
		return err
	}
	defer client.Close()
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	return client.Quit()
}

func ProbeResend(ctx context.Context, cfg ResendConfig) error {
	endpoint, err := url.Parse(cfg.URL)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return fmt.Errorf("invalid resend url")
	}
	probe := endpoint.Scheme + "://" + endpoint.Host
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probe, nil)
	if err != nil {
		return err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return fmt.Errorf("resend connection: %w", err)
	}
	defer resp.Body.Close()
	if strings.TrimSpace(cfg.APIKey) == "" {
		return fmt.Errorf("resend api key is empty")
	}
	return nil
}
