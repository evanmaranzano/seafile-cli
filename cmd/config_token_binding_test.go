package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfigFile stores a config file with the given server and token.
func writeConfigFile(t *testing.T, server, token string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	content := `{"server":"` + server + `","token":"` + token + `"}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestConfigTokenRejectedOnOtherServer proves the saved token never follows a
// --server override: the command fails before any client is built.
func TestConfigTokenRejectedOnOtherServer(t *testing.T) {
	bEnv(t)
	path := writeConfigFile(t, "https://seafile.example.com", "cfg-secret")
	f := &fakeBAPI{}
	opts := bInstall(t, f)

	code, out, errOut := bRun(t, "repo", "list", "--config", path, "--server", "http://evil.test")
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr = %s", code, errOut)
	}
	want := "保存的 token 属于 https://seafile.example.com，要访问 http://evil.test 请用 --token 或 SEAFILE_TOKEN"
	if !strings.Contains(errOut, want) {
		t.Errorf("stderr = %q, want %q", errOut, want)
	}
	if len(*opts) != 0 {
		t.Errorf("client was built: %+v", *opts)
	}
	if len(f.listTypes) != 0 {
		t.Errorf("API was called: %v", f.listTypes)
	}
	if strings.Contains(out+errOut, "cfg-secret") {
		t.Errorf("token leaked: out=%q err=%q", out, errOut)
	}
}

// TestConfigTokenAllowedOnMatchingServer accepts the saved token when the
// target normalizes to the saved server (scheme case, trailing slash), with
// or without an explicit --server.
func TestConfigTokenAllowedOnMatchingServer(t *testing.T) {
	bEnv(t)
	path := writeConfigFile(t, "HTTPS://seafile.example.com/", "cfg-secret")
	f := &fakeBAPI{}
	opts := bInstall(t, f)

	if code, _, errOut := bRun(t, "repo", "list", "--config", path, "--server", "https://seafile.example.com"); code != 0 {
		t.Fatalf("explicit server exit = %d: %s", code, errOut)
	}
	if code, _, errOut := bRun(t, "repo", "list", "--config", path); code != 0 {
		t.Fatalf("config server exit = %d: %s", code, errOut)
	}

	got := *opts
	if len(got) != 2 {
		t.Fatalf("client constructions = %d, want 2", len(got))
	}
	if got[0].Server != "https://seafile.example.com" || got[0].Token != "cfg-secret" {
		t.Errorf("explicit server case = %s/%s, want https://seafile.example.com/cfg-secret", got[0].Server, got[0].Token)
	}
	if got[1].Server != "HTTPS://seafile.example.com" || got[1].Token != "cfg-secret" {
		t.Errorf("config server case = %s/%s, want HTTPS://seafile.example.com/cfg-secret", got[1].Server, got[1].Token)
	}
	if len(f.listTypes) != 2 {
		t.Errorf("API calls = %v, want two", f.listTypes)
	}
}

// TestEnvTokenAllowedOnOtherServer keeps SEAFILE_TOKEN explicit: it may target
// any server even when the config file holds a token for another one.
func TestEnvTokenAllowedOnOtherServer(t *testing.T) {
	bEnv(t)
	t.Setenv("SEAFILE_TOKEN", "env-secret")
	path := writeConfigFile(t, "https://seafile.example.com", "cfg-secret")
	opts := bInstall(t, &fakeBAPI{})

	code, _, errOut := bRun(t, "repo", "list", "--config", path, "--server", "http://other.test")
	if code != 0 {
		t.Fatalf("exit = %d: %s", code, errOut)
	}
	got := *opts
	if len(got) != 1 || got[0].Server != "http://other.test" || got[0].Token != "env-secret" {
		t.Errorf("client options = %+v, want env token on the other server", got)
	}
}

// TestFlagTokenAllowedOnOtherServer keeps --token explicit: it may target any
// server even when the config file holds a token for another one.
func TestFlagTokenAllowedOnOtherServer(t *testing.T) {
	bEnv(t)
	path := writeConfigFile(t, "https://seafile.example.com", "cfg-secret")
	opts := bInstall(t, &fakeBAPI{})

	code, _, errOut := bRun(t, "repo", "list", "--config", path, "--server", "http://other.test", "--token", "flag-secret")
	if code != 0 {
		t.Fatalf("exit = %d: %s", code, errOut)
	}
	got := *opts
	if len(got) != 1 || got[0].Server != "http://other.test" || got[0].Token != "flag-secret" {
		t.Errorf("client options = %+v, want the flag token on the other server", got)
	}
}
