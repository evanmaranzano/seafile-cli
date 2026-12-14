package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestAuthLoginTokenSavesConfig(t *testing.T) {
	bEnv(t)
	cfgPath := filepath.Join(t.TempDir(), "nested", "config.json")
	f := &fakeBAPI{}
	opts := bInstall(t, f)
	code, out, errOut := bRun(t, "auth", "login", "--server", "https://seafile.example.com", "--token", "tok-secret", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "logged in to https://seafile.example.com") {
		t.Errorf("output = %q, want logged in line", out)
	}
	if strings.Contains(out+errOut, "tok-secret") {
		t.Errorf("token leaked to output: out=%q err=%q", out, errOut)
	}
	cfg := bReadConfig(t, cfgPath)
	if cfg.Server != "https://seafile.example.com" || cfg.Token != "tok-secret" {
		t.Errorf("config = %+v, want server and token", cfg)
	}
	got := *opts
	if len(got) != 1 || got[0].Token != "tok-secret" {
		t.Errorf("client options = %+v, want token", got)
	}
}

func TestAuthLoginTokenFromStdin(t *testing.T) {
	bEnv(t)
	previous := stdinReader
	stdinReader = strings.NewReader("tok-stdin\n")
	t.Cleanup(func() { stdinReader = previous })

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, out, errOut := bRun(t, "auth", "login", "--server", "http://example.test", "--token", "-", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	cfg := bReadConfig(t, cfgPath)
	if cfg.Token != "tok-stdin" {
		t.Errorf("config token = %q, want tok-stdin", cfg.Token)
	}
	if strings.Contains(out+errOut, "tok-stdin") {
		t.Errorf("token leaked to output: out=%q err=%q", out, errOut)
	}
}

func TestAuthLoginPassword(t *testing.T) {
	bEnv(t)
	var gotUser, gotSecret, gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api2/auth-token/" {
			t.Errorf("request = %s %s, want POST /api2/auth-token/", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		gotUser = r.PostForm.Get("username")
		gotSecret = r.PostForm.Get(passwordField)
		gotHeader = r.Header.Get("X-SEAFILE-OTP")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"token":"tok-abc"}`)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, out, errOut := bRun(t, "auth", "login", "--server", srv.URL, "--username", "alice", "--secret", "pw", "--otp", "123456", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if gotUser != "alice" || gotSecret != "pw" || gotHeader != "123456" {
		t.Errorf("request = user %q secret %q header %q", gotUser, gotSecret, gotHeader)
	}
	cfg := bReadConfig(t, cfgPath)
	if cfg.Token != "tok-abc" || cfg.Server != srv.URL {
		t.Errorf("config = %+v, want token tok-abc", cfg)
	}
	if strings.Contains(out+errOut, "tok-abc") {
		t.Errorf("token leaked to output: out=%q err=%q", out, errOut)
	}
}

func TestAuthLogin2FARequired(t *testing.T) {
	bEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seafile-OTP", "required")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"non_field_errors":["Two factor auth token is missing."]}`)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", srv.URL, "--username", "alice", "--secret", "pw", "--config", cfgPath)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, "two-factor") || !strings.Contains(errOut, "--otp") {
		t.Errorf("stderr = %q, want two-factor hint", errOut)
	}
	if _, err := os.Stat(cfgPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("config was written despite failed login: %v", err)
	}
}

func TestAuthLoginDryRun(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		pingFn: func(context.Context) error { return errors.New("offline") },
	}
	opts := bInstall(t, f)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	code, out, errOut := bRun(t, "auth", "login", "--server", "http://example.test", "--token", "tok", "--dry-run", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty", out)
	}
	if _, err := os.Stat(cfgPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("config was written in dry-run: %v", err)
	}
	got := *opts
	if len(got) != 1 || !got[0].DryRun {
		t.Errorf("client options = %+v, want DryRun", got)
	}
}

func TestAuthLoginPasswordDryRun(t *testing.T) {
	bEnv(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, out, errOut := bRun(t, "auth", "login", "--server", "http://example.test", "--username", "a", "--secret", "b", "--dry-run", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(errOut, "[dry-run] POST http://example.test/api2/auth-token/") {
		t.Errorf("stderr = %q, want dry-run POST line", errOut)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty", out)
	}
	if _, err := os.Stat(cfgPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("config was written in dry-run: %v", err)
	}
}

func TestAuthLoginEnvToken(t *testing.T) {
	bEnv(t)
	t.Setenv("SEAFILE_TOKEN", "env-token")
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	opts := bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", "http://example.test", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	cfg := bReadConfig(t, cfgPath)
	if cfg.Token != "env-token" {
		t.Errorf("config token = %q, want env-token", cfg.Token)
	}
	got := *opts
	if len(got) != 1 || got[0].Token != "env-token" {
		t.Errorf("client options = %+v, want env token", got)
	}
}

func TestAuthLoginPasswordWithAmbientEnvToken(t *testing.T) {
	bEnv(t)
	t.Setenv("SEAFILE_TOKEN", "ambient-token")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api2/auth-token/" {
			t.Errorf("path = %q, want /api2/auth-token/", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"token":"tok-login-ok"}`)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", srv.URL, "--username", "alice", "--secret", "pw", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	cfg := bReadConfig(t, cfgPath)
	if cfg.Token != "tok-login-ok" {
		t.Errorf("config token = %q, want tok-login-ok", cfg.Token)
	}
}

func TestAuthLoginConflictingCredentials(t *testing.T) {
	bEnv(t)
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", "http://example.test", "--token", "t", "--username", "a", "--secret", "b")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "not both") {
		t.Errorf("stderr = %q, want conflict message", errOut)
	}
}

func TestAuthLoginNoCredentials(t *testing.T) {
	bEnv(t)
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", "http://example.test")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "no credentials") {
		t.Errorf("stderr = %q, want no credentials hint", errOut)
	}
}

func TestAuthLogout(t *testing.T) {
	bEnv(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"server":"http://s","token":"t"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := bRun(t, "auth", "logout", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if _, err := os.Stat(cfgPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("config still exists after logout: %v", err)
	}
	if !strings.Contains(out, "logged out") {
		t.Errorf("output = %q, want logged out line", out)
	}
}

func TestAuthWhoami(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		accountInfoFn: func(context.Context) (*model.Account, error) {
			return &model.Account{Email: "alice@example.com", Name: "Alice", Usage: 1536, Total: 1048576, Institution: "Ops"}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "auth", "whoami")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	for _, want := range []string{"EMAIL", "alice@example.com", "Alice", "1.5 KB", "1.0 MB", "Ops"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}

	code, out, errOut = bRunCreds(t, "auth", "whoami", "--json")
	if code != 0 {
		t.Fatalf("json exit = %d, stderr = %s", code, errOut)
	}
	var acct model.Account
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &acct); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if acct.Email != "alice@example.com" {
		t.Errorf("account = %+v, want alice@example.com", acct)
	}
}

func TestAuthWhoamiUnlimited(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		accountInfoFn: func(context.Context) (*model.Account, error) {
			return &model.Account{Email: "alice@example.com", Usage: 1536, Total: -2}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "auth", "whoami")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "unlimited") {
		t.Errorf("output missing unlimited:\n%s", out)
	}
	if strings.Contains(out, "-2 B") {
		t.Errorf("output shows raw -2 B:\n%s", out)
	}
}

func TestAuthLogoutDryRun(t *testing.T) {
	bEnv(t)
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	content := []byte(`{"server":"http://s","token":"t"}`)
	if err := os.WriteFile(cfgPath, content, 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := bRun(t, "auth", "logout", "--config", cfgPath, "--dry-run")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("config was removed in dry-run: %v", err)
	}
	if string(data) != string(content) {
		t.Errorf("config changed in dry-run: %s", data)
	}
	if !strings.Contains(errOut, "[dry-run] would remove config") {
		t.Errorf("stderr = %q, want dry-run line", errOut)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty", out)
	}
}

func TestAuthLoginRedirectNotFollowed(t *testing.T) {
	bEnv(t)
	followed := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		followed = true
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"token":"stolen"}`)
	}))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", srv.URL, "--username", "alice", "--secret", "pw", "--config", cfgPath)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if followed {
		t.Error("login followed the redirect")
	}
	if _, err := os.Stat(cfgPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("config written after redirect: %v", err)
	}
	if !strings.Contains(errOut, "login failed") {
		t.Errorf("stderr = %q, want login failure", errOut)
	}
}

func TestAuthLoginErrorMessageRedactsSecret(t *testing.T) {
	bEnv(t)
	const secret = "t0p-secret-qj"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		msg := "login rejected for " + r.PostForm.Get(passwordField)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"non_field_errors": []string{msg}})
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", srv.URL, "--username", "alice", "--secret", secret, "--config", cfgPath)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if strings.Contains(errOut, secret) {
		t.Errorf("stderr echoed the secret: %q", errOut)
	}
	if !strings.Contains(errOut, "***") {
		t.Errorf("stderr = %q, want redacted message", errOut)
	}
}

func TestAuthLoginInvalidOTP(t *testing.T) {
	bEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seafile-OTP", "required")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"non_field_errors":["Two factor auth token is invalid."]}`)
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "auth", "login", "--server", srv.URL, "--username", "alice", "--secret", "pw", "--otp", "000000", "--config", cfgPath)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, "rejected") || !strings.Contains(errOut, "--otp") {
		t.Errorf("stderr = %q, want rejected-code hint", errOut)
	}
}

func TestDefaultConfigPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		dir := t.TempDir()
		t.Setenv("APPDATA", dir)
		path, err := configFilePath("")
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(dir, "seafile-cli", "config.json")
		if path != want {
			t.Errorf("path = %q, want %q", path, want)
		}
		return
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := configFilePath("")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".config", "seafile-cli", "config.json")
	if path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
}

func TestServerNormalization(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	opts := bInstall(t, f)
	code, _, errOut := bRun(t, "repo", "list", "--server", "seafile.example.com", "--token", "t")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	got := *opts
	if len(got) != 1 || got[0].Server != "http://seafile.example.com" {
		t.Errorf("server = %+v, want http://seafile.example.com", got)
	}
}
