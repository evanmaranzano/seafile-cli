package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/evanmaranzano/seafile-cli/internal/api"
	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "auth",
		Name:    "login",
		Usage:   "auth login [--username USER --secret PASSWORD [--otp CODE]] | [--token TOKEN]",
		Summary: "Sign in and save the token to the config file",
		Risk:    RiskWrite,
		Flags: []Flag{
			{Name: "username", Type: FlagString, Usage: "account email or username"},
			{Name: "secret", Type: FlagString, Usage: "account password"},
			{Name: "otp", Type: FlagString, Usage: "two-factor authentication code"},
		},
		Run: runAuthLogin,
	})
	Register(&Command{
		Domain:  "auth",
		Name:    "whoami",
		Usage:   "auth whoami",
		Summary: "Show the signed-in account",
		Risk:    RiskRead,
		Run:     runAuthWhoami,
	})
	Register(&Command{
		Domain:  "auth",
		Name:    "logout",
		Usage:   "auth logout",
		Summary: "Remove the saved config file",
		Risk:    RiskWrite,
		Run:     runAuthLogout,
	})
}

// config is the on-disk config file.
type config struct {
	Server string `json:"server"`
	Token  string `json:"token"`
}

// passwordField is the form field name seahub's auth-token endpoint expects.
const passwordField = "password"

func runAuthLogin(c *Context) error {
	if len(c.Args) != 0 {
		return Usagef("usage: seafile-cli auth login [--username USER --secret PASSWORD [--otp CODE]] | [--token TOKEN]")
	}
	username := strings.TrimSpace(c.Str("username"))
	secret := c.Str("secret")
	otp := strings.TrimSpace(c.Str("otp"))
	tokenFlag := strings.TrimSpace(c.Flags["token"]) != ""
	envToken := strings.TrimSpace(os.Getenv("SEAFILE_TOKEN")) != ""

	if username != "" || secret != "" || otp != "" {
		if username == "" || secret == "" {
			return Usagef("--username and --secret must be provided together")
		}
		if tokenFlag {
			return Usagef("use either --token or --username/--secret, not both")
		}
		if c.Server == "" {
			return Usagef("no server configured: pass --server or set SEAFILE_SERVER")
		}
		return authLoginPassword(c, username, secret, otp)
	}
	if !tokenFlag && !envToken {
		return Usagef("no credentials: pass --token (or --token -), or --username and --secret")
	}
	if c.Server == "" {
		return Usagef("no server configured: pass --server or set SEAFILE_SERVER")
	}
	if c.Token == "" {
		return Usagef("no token provided")
	}
	return authLoginToken(c, c.Token)
}

func authLoginToken(c *Context, token string) error {
	client := newAPIClient(api.Options{
		Server:    c.Server,
		Token:     token,
		DryRun:    c.DryRun,
		Verbose:   c.Bool("verbose"),
		UserAgent: userAgent(),
		Log:       c.Err,
	})
	err := client.Ping(context.Background())
	if c.DryRun {
		// The client printed the request it would send; nothing is stored.
		return nil
	}
	if err != nil {
		return fmt.Errorf("token check failed: %w", err)
	}
	path, err := configFilePath(c.Str("config"))
	if err != nil {
		return err
	}
	if err := writeConfig(path, config{Server: c.Server, Token: token}); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return authLoginOutput(c, path)
}

func authLoginPassword(c *Context, username, secret, otp string) error {
	endpoint := strings.TrimRight(c.Server, "/") + "/api2/auth-token/"
	if c.DryRun {
		fmt.Fprintf(c.Err, "[dry-run] POST %s\n", endpoint)
		return nil
	}
	token, err := fetchAuthToken(context.Background(), c.Server, username, secret, otp)
	if err != nil {
		return err
	}
	path, err := configFilePath(c.Str("config"))
	if err != nil {
		return err
	}
	if err := writeConfig(path, config{Server: c.Server, Token: token}); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return authLoginOutput(c, path)
}

func authLoginOutput(c *Context, path string) error {
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"server":    c.Server,
			"config":    path,
			"logged_in": true,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "logged in to %s; config saved to %s\n", c.Server, path)
	return nil
}

// fetchAuthToken posts the credentials to the auth-token endpoint. Seafile
// returns {"token": ...} on success and a 400 with the X-Seafile-OTP header
// when a two-factor code is required or rejected. Current seahub reads the
// code from the X-SEAFILE-OTP request header. Redirects are never followed so
// the credentials cannot be replayed to another location.
func fetchAuthToken(ctx context.Context, server, username, secret, otp string) (string, error) {
	form := url.Values{}
	form.Set("username", username)
	form.Set(passwordField, secret)
	endpoint := strings.TrimRight(server, "/") + "/api2/auth-token/"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("login request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent())
	if otp != "" {
		req.Header.Set("X-SEAFILE-OTP", otp)
	}
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read login response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		if strings.EqualFold(resp.Header.Get("X-Seafile-OTP"), "required") {
			if otp == "" {
				return "", errors.New("login failed: two-factor authentication required; re-run with --otp CODE")
			}
			return "", errors.New("login failed: two-factor authentication code was rejected; check --otp")
		}
		return "", fmt.Errorf("login failed: HTTP %d: %s", resp.StatusCode, serverMessage(body, secret))
	}
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("login failed: unexpected response (two-factor authentication may be required; re-run with --otp): %w", err)
	}
	if payload.Token == "" {
		return "", errors.New("login failed: response did not contain a token (two-factor authentication may be required; re-run with --otp)")
	}
	return payload.Token, nil
}

// serverMessage extracts a known error message from a login failure response.
// Only the documented JSON fields are read, the submitted secret is redacted,
// and unknown bodies are never echoed.
func serverMessage(body []byte, secret string) string {
	var payload struct {
		NonFieldErrors []string `json:"non_field_errors"`
		Detail         string   `json:"detail"`
		ErrorMsg       string   `json:"error_msg"`
		Message        string   `json:"message"`
	}
	var text string
	if json.Unmarshal(body, &payload) == nil {
		for _, s := range payload.NonFieldErrors {
			if s != "" {
				text = s
				break
			}
		}
		if text == "" {
			text = payload.Detail
		}
		if text == "" {
			text = payload.ErrorMsg
		}
		if text == "" {
			text = payload.Message
		}
	}
	if text == "" {
		return "unexpected response body"
	}
	text = redactSecret(text, secret)
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > 300 {
		text = string(runes[:300]) + "..."
	}
	return text
}

// redactSecret removes the submitted secret (also in URL-encoded forms) from
// a message before it is shown.
func redactSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	for _, form := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
		if form != "" {
			text = strings.ReplaceAll(text, form, "***")
		}
	}
	return text
}

func runAuthWhoami(c *Context) error {
	if len(c.Args) != 0 {
		return Usagef("usage: seafile-cli auth whoami")
	}
	acct, err := c.API.AccountInfo(context.Background())
	if err != nil {
		return err
	}
	if acct == nil {
		acct = &model.Account{}
	}
	rows := [][]string{{
		acct.Email,
		acct.Name,
		cli.Bytes(acct.Usage),
		quotaAmount(acct.Total),
		acct.Institution,
	}}
	return cli.Emit(c.Out, c.JSON, c.JQ, acct, []string{"EMAIL", "NAME", "USAGE", "TOTAL", "INSTITUTION"}, rows)
}

func runAuthLogout(c *Context) error {
	if len(c.Args) != 0 {
		return Usagef("usage: seafile-cli auth logout")
	}
	path, err := configFilePath(c.Str("config"))
	if err != nil {
		return err
	}
	if c.DryRun {
		fmt.Fprintf(c.Err, "[dry-run] would remove config %s\n", path)
		return nil
	}
	err = os.Remove(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove config %s: %w", path, err)
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"logged_out": true,
			"config":     path,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "logged out (config removed: %s)\n", path)
	return nil
}

// --- config file ---

func configFilePath(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir() // %AppData%
		if err != nil {
			return "", fmt.Errorf("locate config directory: %w", err)
		}
		return filepath.Join(dir, "seafile-cli", "config.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory: %w", err)
	}
	return filepath.Join(home, ".config", "seafile-cli", "config.json"), nil
}

func loadConfig(path string) (config, error) {
	var cfg config
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %s: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, nil
}

// writeConfig writes the config atomically: a temp file in the same directory,
// then a rename. Permissions are best effort: 0600 for the file, 0700 for the dir.
func writeConfig(path string, cfg config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".seafile-cli-config-*")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	committed = true
	return nil
}
