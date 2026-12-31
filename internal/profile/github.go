package profile

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pitaya-md/sync/internal/domain"
)

const maxGitHubAnswer = 1 << 20

type GitHubApp struct {
	ClientID     string
	ClientSecret string
	URL          string
	APIURL       string
	ReturnURL    string
}

type GitHubClient struct {
	app    GitHubApp
	client *http.Client
}

func NewGitHubClient(app GitHubApp) *GitHubClient {
	return &GitHubClient{app: app, client: &http.Client{Timeout: 10 * time.Second}}
}

func (c *GitHubClient) SignInURL(state, challenge string) string {
	return c.app.URL + "/login/oauth/authorize?" + url.Values{
		"client_id": {c.app.ClientID}, "redirect_uri": {c.app.ReturnURL}, "state": {state},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}.Encode()
}

func (c *GitHubClient) Account(ctx context.Context, code, verifier string) (domain.GitHubAccount, error) {
	token, err := c.exchange(ctx, code, verifier)
	if err != nil {
		return domain.GitHubAccount{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.app.APIURL+"/user", nil)
	if err != nil {
		return domain.GitHubAccount{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	var user struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if err := c.send(req, &user); err != nil {
		return domain.GitHubAccount{}, err
	}
	if user.ID <= 0 || user.Login == "" {
		return domain.GitHubAccount{}, fmt.Errorf("%w: answer without an account", domain.ErrGitHubUnavailable)
	}
	return domain.GitHubAccount{ID: user.ID, Login: user.Login}, nil
}

func (c *GitHubClient) exchange(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"client_id": {c.app.ClientID}, "client_secret": {c.app.ClientSecret}, "redirect_uri": {c.app.ReturnURL},
		"code": {code}, "code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.app.URL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var answer struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := c.send(req, &answer); err != nil {
		return "", err
	}
	if answer.Error == "bad_verification_code" {
		return "", domain.ErrGitHubRefused
	}
	if answer.AccessToken == "" {
		return "", fmt.Errorf("%w: %s", domain.ErrGitHubUnavailable, answer.Error)
	}
	return answer.AccessToken, nil
}

func (c *GitHubClient) send(req *http.Request, answer any) error {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "pitaya-sync")
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrGitHubUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", domain.ErrGitHubUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxGitHubAnswer)).Decode(answer); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrGitHubUnavailable, err)
	}
	return nil
}
