package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/api"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

// fakeBAPI is the fake client for the cli-core tests (B slice). The C slice's
// tests use fakeC, so the two never collide.
type fakeBAPI struct {
	api.API // methods this fake does not exercise are never called

	pingFn        func(context.Context) error
	accountInfoFn func(context.Context) (*model.Account, error)
	listReposFn   func(context.Context, string) ([]model.Repo, error)
	resolveRepoFn func(context.Context, string) (*model.Repo, error)
	repoInfoFn    func(context.Context, string) (*model.Repo, error)
	createRepoFn  func(context.Context, string, string) (*model.Repo, error)
	renameRepoFn  func(context.Context, string, string) error
	deleteRepoFn  func(context.Context, string) error
	listDirFn     func(context.Context, string, string, bool) ([]model.Dirent, error)
	fileMetaFn    func(context.Context, string, string) (*model.FileMeta, error)
	downloadFn    func(context.Context, string, string, io.Writer) error
	uploadFn      func(context.Context, string, string, string, bool) (*model.FileMeta, error)
	mkdirFn       func(context.Context, string, string) error
	removeDirFn   func(context.Context, string, string) error
	removeFileFn  func(context.Context, string, string) error
	renameFn      func(context.Context, string, string, string) error
	moveFn        func(context.Context, string, string, string) error
	searchFn      func(context.Context, string, string) ([]model.SearchHit, error)

	resolvedArgs []string
	deletedRepos []string
	listTypes    []string
	listDirs     []fakeBListCall
	mkdirs       []string
	removedDirs  []string
	removedFiles []string
	renames      []string
	moves        []string
}

type fakeBListCall struct {
	RepoID    string
	Path      string
	Recursive bool
}

func (f *fakeBAPI) Ping(ctx context.Context) error {
	if f.pingFn != nil {
		return f.pingFn(ctx)
	}
	return nil
}

func (f *fakeBAPI) AccountInfo(ctx context.Context) (*model.Account, error) {
	if f.accountInfoFn != nil {
		return f.accountInfoFn(ctx)
	}
	return &model.Account{Email: "alice@example.com", Name: "Alice"}, nil
}

func (f *fakeBAPI) ListRepos(ctx context.Context, typ string) ([]model.Repo, error) {
	f.listTypes = append(f.listTypes, typ)
	if f.listReposFn != nil {
		return f.listReposFn(ctx, typ)
	}
	return nil, nil
}

func (f *fakeBAPI) ResolveRepo(ctx context.Context, nameOrID string) (*model.Repo, error) {
	f.resolvedArgs = append(f.resolvedArgs, nameOrID)
	if f.resolveRepoFn != nil {
		return f.resolveRepoFn(ctx, nameOrID)
	}
	return &model.Repo{ID: "id-" + nameOrID, Name: nameOrID, Type: "mine"}, nil
}

func (f *fakeBAPI) RepoInfo(ctx context.Context, repoID string) (*model.Repo, error) {
	if f.repoInfoFn != nil {
		return f.repoInfoFn(ctx, repoID)
	}
	return &model.Repo{ID: repoID, Name: repoID}, nil
}

func (f *fakeBAPI) CreateRepo(ctx context.Context, name, desc string) (*model.Repo, error) {
	if f.createRepoFn != nil {
		return f.createRepoFn(ctx, name, desc)
	}
	return &model.Repo{ID: "id-" + name, Name: name}, nil
}

func (f *fakeBAPI) RenameRepo(ctx context.Context, repoID, newName string) error {
	if f.renameRepoFn != nil {
		return f.renameRepoFn(ctx, repoID, newName)
	}
	return nil
}

func (f *fakeBAPI) DeleteRepo(ctx context.Context, repoID string) error {
	f.deletedRepos = append(f.deletedRepos, repoID)
	if f.deleteRepoFn != nil {
		return f.deleteRepoFn(ctx, repoID)
	}
	return nil
}

func (f *fakeBAPI) ListDir(ctx context.Context, repoID, path string, recursive bool) ([]model.Dirent, error) {
	f.listDirs = append(f.listDirs, fakeBListCall{RepoID: repoID, Path: path, Recursive: recursive})
	if f.listDirFn != nil {
		return f.listDirFn(ctx, repoID, path, recursive)
	}
	return nil, nil
}

func (f *fakeBAPI) FileMeta(ctx context.Context, repoID, path string) (*model.FileMeta, error) {
	if f.fileMetaFn != nil {
		return f.fileMetaFn(ctx, repoID, path)
	}
	return &model.FileMeta{Name: path, RepoID: repoID, Path: path}, nil
}

func (f *fakeBAPI) Download(ctx context.Context, repoID, path string, w io.Writer) error {
	if f.downloadFn != nil {
		return f.downloadFn(ctx, repoID, path, w)
	}
	return nil
}

func (f *fakeBAPI) Upload(ctx context.Context, repoID, dir, localPath string, replace bool) (*model.FileMeta, error) {
	if f.uploadFn != nil {
		return f.uploadFn(ctx, repoID, dir, localPath, replace)
	}
	return &model.FileMeta{Name: filepath.Base(localPath), Path: dir}, nil
}

func (f *fakeBAPI) Mkdir(ctx context.Context, repoID, path string) error {
	f.mkdirs = append(f.mkdirs, repoID+"|"+path)
	if f.mkdirFn != nil {
		return f.mkdirFn(ctx, repoID, path)
	}
	return nil
}

func (f *fakeBAPI) RemoveDir(ctx context.Context, repoID, path string) error {
	f.removedDirs = append(f.removedDirs, repoID+"|"+path)
	if f.removeDirFn != nil {
		return f.removeDirFn(ctx, repoID, path)
	}
	return nil
}

func (f *fakeBAPI) RemoveFile(ctx context.Context, repoID, path string) error {
	f.removedFiles = append(f.removedFiles, repoID+"|"+path)
	if f.removeFileFn != nil {
		return f.removeFileFn(ctx, repoID, path)
	}
	return nil
}

func (f *fakeBAPI) Rename(ctx context.Context, repoID, path, newName string) error {
	f.renames = append(f.renames, repoID+"|"+path+"|"+newName)
	if f.renameFn != nil {
		return f.renameFn(ctx, repoID, path, newName)
	}
	return nil
}

func (f *fakeBAPI) Move(ctx context.Context, repoID, path, dstDir string) error {
	f.moves = append(f.moves, repoID+"|"+path+"|"+dstDir)
	if f.moveFn != nil {
		return f.moveFn(ctx, repoID, path, dstDir)
	}
	return nil
}

func (f *fakeBAPI) Search(ctx context.Context, keyword, repoID string) ([]model.SearchHit, error) {
	if f.searchFn != nil {
		return f.searchFn(ctx, keyword, repoID)
	}
	return nil, nil
}

// bEnv points the config directory at throwaway directories and clears the
// Seafile environment variables.
func TestUserAgentCarriesVersion(t *testing.T) {
	previous := Version
	Version = "9.9.9"
	t.Cleanup(func() { Version = previous })
	if got := userAgent(); got != "seafile-cli/9.9.9" {
		t.Errorf("userAgent() = %q, want seafile-cli/9.9.9", got)
	}
}

func bEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SEAFILE_SERVER", "")
	t.Setenv("SEAFILE_TOKEN", "")
}

// bInstall routes client construction to f and records the options used.
func bInstall(t *testing.T, f api.API) *[]api.Options {
	t.Helper()
	var got []api.Options
	previous := newAPIClient
	newAPIClient = func(opts api.Options) api.API {
		got = append(got, opts)
		return f
	}
	t.Cleanup(func() { newAPIClient = previous })
	return &got
}

func bRun(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code = Execute(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// bRunCreds runs with the server and token flags every API command needs.
func bRunCreds(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	args = append(args, "--server", "http://example.test", "--token", "test-token")
	return bRun(t, args...)
}

func bReadConfig(t *testing.T, path string) config {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	var cfg config
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("parse config: %v\n%s", err, data)
	}
	return cfg
}

// --- root: help, dispatch, flags, schema ---

func TestRootHelp(t *testing.T) {
	bEnv(t)
	code, out, _ := bRun(t, "--help")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"auth:", "repo:", "file:", "schema:", "Global flags", "--dry-run", "--jq"} {
		if !strings.Contains(out, want) {
			t.Errorf("help missing %q:\n%s", want, out)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	bEnv(t)
	code, _, errOut := bRun(t, "repo", "bogus")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "unknown command") {
		t.Errorf("stderr = %q, want unknown command", errOut)
	}
}

func TestUnknownFlag(t *testing.T) {
	bEnv(t)
	code, _, errOut := bRun(t, "repo", "list", "--bogus")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "unknown flag: --bogus") {
		t.Errorf("stderr = %q, want unknown flag", errOut)
	}
}

func TestInvalidJQIsUsageError(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	opts := bInstall(t, f)
	code, _, errOut := bRunCreds(t, "repo", "list", "--jq", ".[")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "invalid --jq expression") {
		t.Errorf("stderr = %q, want invalid --jq expression", errOut)
	}
	if len(*opts) != 0 {
		t.Errorf("invalid jq built an API client: %d", len(*opts))
	}
}

func TestInvalidJQCompileIsUsageError(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	opts := bInstall(t, f)
	code, _, errOut := bRunCreds(t, "repo", "list", "--jq", "$nope")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "invalid --jq expression") {
		t.Errorf("stderr = %q, want invalid --jq expression", errOut)
	}
	if len(*opts) != 0 {
		t.Errorf("invalid jq built an API client: %d", len(*opts))
	}
}

func TestBareDomainShowsMethods(t *testing.T) {
	bEnv(t)
	code, out, _ := bRun(t, "repo")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"Methods:", "list", "remove", "high-risk-write"} {
		if !strings.Contains(out, want) {
			t.Errorf("domain help missing %q:\n%s", want, out)
		}
	}
}

func TestDomainHelpFlag(t *testing.T) {
	bEnv(t)
	code, out, _ := bRun(t, "file", "--help")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"download", "upload", "--dir", "seafile-cli file"} {
		if !strings.Contains(out, want) {
			t.Errorf("domain help missing %q:\n%s", want, out)
		}
	}
}

func TestCommandHelpDotted(t *testing.T) {
	bEnv(t)
	code, out, _ := bRun(t, "repo.list", "--help")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"seafile-cli repo list", "--type", "Risk: read", "-h, --help"} {
		if !strings.Contains(out, want) {
			t.Errorf("command help missing %q:\n%s", want, out)
		}
	}
}

func TestFlagsBeforeCommand(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		listReposFn: func(context.Context, string) ([]model.Repo, error) {
			return []model.Repo{{Name: "docs", ID: "id1", Type: "mine"}}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRun(t, "--json", "repo", "list", "--server", "http://example.test", "--token", "test-token")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !json.Valid([]byte(strings.TrimSpace(out))) {
		t.Fatalf("stdout is not valid JSON:\n%s", out)
	}
}

func TestSchemaList(t *testing.T) {
	bEnv(t)
	code, out, _ := bRun(t, "schema")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"repo.list", "file.download", "auth.login", "COMMAND", "RISK"} {
		if !strings.Contains(out, want) {
			t.Errorf("schema list missing %q:\n%s", want, out)
		}
	}
}

func TestSchemaDetailJSON(t *testing.T) {
	bEnv(t)
	code, out, errOut := bRun(t, "schema", "repo.list", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	var entry schemaEntry
	if err := json.Unmarshal([]byte(out), &entry); err != nil {
		t.Fatalf("schema JSON: %v\n%s", err, out)
	}
	if entry.Command != "repo.list" || entry.Risk != "read" {
		t.Errorf("entry = %+v, want repo.list/read", entry)
	}
	found := false
	for _, f := range entry.Flags {
		if f.Name == "type" && f.Type == "string" {
			found = true
		}
	}
	if !found {
		t.Errorf("flags = %+v, want the type flag", entry.Flags)
	}
}

func TestSchemaFileRmNotes(t *testing.T) {
	bEnv(t)
	code, out, _ := bRun(t, "schema", "file.rm")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	for _, want := range []string{"risk: high-risk-write", "high-risk-write", "--yes"} {
		if !strings.Contains(out, want) {
			t.Errorf("schema detail missing %q:\n%s", want, out)
		}
	}
}

func TestSchemaUnknownCommand(t *testing.T) {
	bEnv(t)
	code, _, errOut := bRun(t, "schema", "nope.nope")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "unknown command") {
		t.Errorf("stderr = %q, want unknown command", errOut)
	}
}

func TestMissingToken(t *testing.T) {
	bEnv(t)
	code, _, errOut := bRun(t, "repo", "list", "--server", "http://example.test")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, "no token") {
		t.Errorf("stderr = %q, want no token hint", errOut)
	}
}

func TestUsageBeforeCredentials(t *testing.T) {
	bEnv(t)
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRun(t, "repo", "info")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "usage: seafile-cli repo info") || strings.Contains(errOut, "no token") {
		t.Errorf("stderr = %q, want the usage error before the credential error", errOut)
	}
	code, _, errOut = bRun(t, "share", "create")
	if code != 2 {
		t.Fatalf("share create exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "usage: seafile-cli share create") {
		t.Errorf("stderr = %q, want share create usage", errOut)
	}
}

func TestBoolFlagValueValidation(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "rm", "docs", "/a.txt", "--dir=typo")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, `invalid value "typo"`) {
		t.Errorf("stderr = %q, want invalid value", errOut)
	}
	if len(f.removedFiles)+len(f.removedDirs)+len(f.resolvedArgs) != 0 {
		t.Errorf("API ran despite an invalid bool: files=%v dirs=%v resolved=%v", f.removedFiles, f.removedDirs, f.resolvedArgs)
	}
	if code, _, _ := bRunCreds(t, "repo", "list", "--json=maybe"); code != 2 {
		t.Errorf("--json=maybe exit = %d, want 2", code)
	}
	if code, _, _ := bRunCreds(t, "repo", "list", "--json=1"); code != 0 {
		t.Errorf("--json=1 exit = %d, want 0", code)
	}
}

func TestIntFlagValueValidation(t *testing.T) {
	bEnv(t)
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRunCreds(t, "share", "create", "docs", "/a.txt", "--expire-days", "abc")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, `invalid value "abc"`) {
		t.Errorf("stderr = %q, want invalid value", errOut)
	}
	// A valid int must still reach the argument-count check.
	code, _, errOut = bRunCreds(t, "share", "create", "docs", "--expire-days", "7")
	if code != 2 || !strings.Contains(errOut, "usage: seafile-cli share create") {
		t.Errorf("valid int exit = %d, stderr = %q; want the arg-count usage error", code, errOut)
	}
}

func TestArgSpecsCoverRegistry(t *testing.T) {
	for _, c := range registry {
		if _, ok := commandArgs[c.Domain+"."+c.Name]; !ok {
			t.Errorf("command %s.%s has no arg spec in commandArgs", c.Domain, c.Name)
		}
	}
}

func TestConfigPrecedence(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	opts := bInstall(t, f)
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"server":"http://cfg","token":"cfg-token"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if code, _, errOut := bRun(t, "repo", "list", "--config", path, "--server", "http://flag", "--token", "flag-token"); code != 0 {
		t.Fatalf("flag run exit = %d: %s", code, errOut)
	}
	t.Setenv("SEAFILE_SERVER", "http://env")
	t.Setenv("SEAFILE_TOKEN", "env-token")
	if code, _, errOut := bRun(t, "repo", "list", "--config", path); code != 0 {
		t.Fatalf("env run exit = %d: %s", code, errOut)
	}
	t.Setenv("SEAFILE_SERVER", "")
	t.Setenv("SEAFILE_TOKEN", "")
	if code, _, errOut := bRun(t, "repo", "list", "--config", path); code != 0 {
		t.Fatalf("config run exit = %d: %s", code, errOut)
	}

	got := *opts
	if len(got) != 3 {
		t.Fatalf("client constructions = %d, want 3", len(got))
	}
	cases := []struct{ server, token string }{
		{"http://flag", "flag-token"},
		{"http://env", "env-token"},
		{"http://cfg", "cfg-token"},
	}
	for i, want := range cases {
		if got[i].Server != want.server || got[i].Token != want.token {
			t.Errorf("case %d = %s/%s, want %s/%s", i, got[i].Server, got[i].Token, want.server, want.token)
		}
	}
}

func TestNoArgsShowsHelp(t *testing.T) {
	bEnv(t)
	code, out, _ := bRun(t)
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !strings.Contains(out, "Usage:") || !strings.Contains(out, "repo:") {
		t.Errorf("output = %q, want root help", out)
	}
}

func TestSchemaListJSON(t *testing.T) {
	bEnv(t)
	code, out, errOut := bRun(t, "schema", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	var entries []schemaEntry
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &entries); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if len(entries) < 10 {
		t.Fatalf("entries = %d, want the full command surface", len(entries))
	}
	found := false
	for _, e := range entries {
		if e.Command == "file.rm" && strings.Contains(e.Notes, "high-risk-write") {
			found = true
		}
	}
	if !found {
		t.Errorf("schema list missing file.rm high-risk note: %+v", entries)
	}
}

func TestHighRiskGateCoversOtherDomains(t *testing.T) {
	bEnv(t)
	bInstall(t, &fakeBAPI{})
	code, _, errOut := bRunCreds(t, "trash", "clean", "docs")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "pass --yes") {
		t.Errorf("stderr = %q, want --yes hint", errOut)
	}
}

func TestDryRunResolveFallbackAcrossDomains(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		resolveRepoFn: func(context.Context, string) (*model.Repo, error) {
			return nil, errors.New("offline")
		},
		searchFn: func(_ context.Context, keyword, repoID string) ([]model.SearchHit, error) {
			if keyword != "x" || repoID != "docs" {
				t.Errorf("Search(%q, %q), want x/docs", keyword, repoID)
			}
			return nil, nil
		},
	}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "search", "x", "--repo", "docs", "--dry-run")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 in dry-run (stderr %s)", code, errOut)
	}
}

// TestSearchImplicitCommand covers the single-level "search <keyword>" domain
// registered by the domains slice: the domain doubles as the method name.
func TestSearchImplicitCommand(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		searchFn: func(_ context.Context, keyword, repoID string) ([]model.SearchHit, error) {
			if keyword != "report" || repoID != "id-docs" {
				t.Errorf("Search(%q, %q), want report/id-docs", keyword, repoID)
			}
			return []model.SearchHit{{
				RepoID: "id-docs", Repo: "docs", Path: "/q3/report.pdf", Name: "report.pdf", Size: 10,
			}}, nil
		},
	}
	bInstall(t, f)
	// A command flag may appear before the keyword, because "search" alone
	// already resolves to the single-level command.
	code, out, errOut := bRunCreds(t, "search", "--repo", "docs", "report")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "report.pdf") {
		t.Errorf("output = %q, want search hit", out)
	}
}
