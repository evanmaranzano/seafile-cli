package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/api"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

// fakeC is the command-layer test double. It embeds api.API so methods a test
// does not stub fall through to the nil interface (a loud panic), and overrides
// every method the domain commands use.
type fakeC struct {
	api.API

	resolveRepoFn  func(context.Context, string) (*model.Repo, error)
	searchFn       func(context.Context, string, string) ([]model.SearchHit, error)
	listShareFn    func(context.Context, string, string) ([]model.ShareLink, error)
	getShareFn     func(context.Context, string) (*model.ShareLink, error)
	createShareFn  func(context.Context, string, string, api.ShareOpts) (*model.ShareLink, error)
	deleteShareFn  func(context.Context, string) error
	starFn         func(context.Context, string, string) error
	unstarFn       func(context.Context, string, string) error
	listStarFn     func(context.Context) ([]model.StarredItem, error)
	historyFn      func(context.Context, string, string) ([]model.HistoryEntry, error)
	trashListFn    func(context.Context, string) ([]model.TrashEntry, error)
	trashRestoreFn func(context.Context, string, string) error
	trashCleanFn   func(context.Context, string) error
	accountInfoFn  func(context.Context) (*model.Account, error)
	quotaFn        func(context.Context) (*model.Quota, error)

	resolved      []string
	starCalls     []string
	unstarCalls   []string
	shareOpts     []api.ShareOpts
	deletedShares []string
	restored      []string
	cleaned       []string
}

func (f *fakeC) ResolveRepo(ctx context.Context, nameOrID string) (*model.Repo, error) {
	f.resolved = append(f.resolved, nameOrID)
	if f.resolveRepoFn != nil {
		return f.resolveRepoFn(ctx, nameOrID)
	}
	return &model.Repo{ID: "id-" + nameOrID, Name: nameOrID}, nil
}

func (f *fakeC) Search(ctx context.Context, keyword, repoID string) ([]model.SearchHit, error) {
	if f.searchFn != nil {
		return f.searchFn(ctx, keyword, repoID)
	}
	return nil, nil
}

func (f *fakeC) ListShareLinks(ctx context.Context, repoID, path string) ([]model.ShareLink, error) {
	if f.listShareFn != nil {
		return f.listShareFn(ctx, repoID, path)
	}
	return nil, nil
}

func (f *fakeC) GetShareLink(ctx context.Context, token string) (*model.ShareLink, error) {
	if f.getShareFn != nil {
		return f.getShareFn(ctx, token)
	}
	return nil, nil
}

func (f *fakeC) CreateShareLink(ctx context.Context, repoID, path string, opts api.ShareOpts) (*model.ShareLink, error) {
	f.shareOpts = append(f.shareOpts, opts)
	if f.createShareFn != nil {
		return f.createShareFn(ctx, repoID, path, opts)
	}
	return &model.ShareLink{Token: "tok", Link: "http://example/f/tok/"}, nil
}

func (f *fakeC) DeleteShareLink(ctx context.Context, token string) error {
	f.deletedShares = append(f.deletedShares, token)
	if f.deleteShareFn != nil {
		return f.deleteShareFn(ctx, token)
	}
	return nil
}

func (f *fakeC) Star(ctx context.Context, repoID, path string) error {
	f.starCalls = append(f.starCalls, repoID+"|"+path)
	if f.starFn != nil {
		return f.starFn(ctx, repoID, path)
	}
	return nil
}

func (f *fakeC) Unstar(ctx context.Context, repoID, path string) error {
	f.unstarCalls = append(f.unstarCalls, repoID+"|"+path)
	if f.unstarFn != nil {
		return f.unstarFn(ctx, repoID, path)
	}
	return nil
}

func (f *fakeC) ListStarred(ctx context.Context) ([]model.StarredItem, error) {
	if f.listStarFn != nil {
		return f.listStarFn(ctx)
	}
	return nil, nil
}

func (f *fakeC) FileHistory(ctx context.Context, repoID, path string) ([]model.HistoryEntry, error) {
	if f.historyFn != nil {
		return f.historyFn(ctx, repoID, path)
	}
	return nil, nil
}

func (f *fakeC) TrashList(ctx context.Context, repoID string) ([]model.TrashEntry, error) {
	if f.trashListFn != nil {
		return f.trashListFn(ctx, repoID)
	}
	return nil, nil
}

func (f *fakeC) TrashRestore(ctx context.Context, repoID, path string) error {
	f.restored = append(f.restored, repoID+"|"+path)
	if f.trashRestoreFn != nil {
		return f.trashRestoreFn(ctx, repoID, path)
	}
	return nil
}

func (f *fakeC) TrashClean(ctx context.Context, repoID string) error {
	f.cleaned = append(f.cleaned, repoID)
	if f.trashCleanFn != nil {
		return f.trashCleanFn(ctx, repoID)
	}
	return nil
}

func (f *fakeC) AccountInfo(ctx context.Context) (*model.Account, error) {
	if f.accountInfoFn != nil {
		return f.accountInfoFn(ctx)
	}
	return &model.Account{}, nil
}

func (f *fakeC) Quota(ctx context.Context) (*model.Quota, error) {
	if f.quotaFn != nil {
		return f.quotaFn(ctx)
	}
	return &model.Quota{}, nil
}

func cTestCommand(t *testing.T, domain, name string) *Command {
	t.Helper()
	for _, cmd := range registry {
		if cmd.Domain == domain && cmd.Name == name {
			return cmd
		}
	}
	t.Fatalf("command %s %s is not registered", domain, name)
	return nil
}

func cTestRunWith(t *testing.T, domain, name string, f api.API, jsonMode bool, jq string, flags map[string]string, args ...string) (string, error) {
	t.Helper()
	if flags == nil {
		flags = map[string]string{}
	}
	var out bytes.Buffer
	c := &Context{
		Cmd:   cTestCommand(t, domain, name),
		Args:  args,
		Flags: flags,
		API:   f,
		JSON:  jsonMode,
		JQ:    jq,
		Out:   &out,
		Err:   &out,
	}
	err := c.Cmd.Run(c)
	return out.String(), err
}

func cTestRun(t *testing.T, domain, name string, f api.API, flags map[string]string, args ...string) (string, error) {
	t.Helper()
	return cTestRunWith(t, domain, name, f, false, "", flags, args...)
}

func cRequireUsage(t *testing.T, err error) {
	t.Helper()
	var ue *UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("want UsageError, got %v", err)
	}
}

func TestSearchHuman(t *testing.T) {
	f := &fakeC{
		searchFn: func(_ context.Context, keyword, repoID string) ([]model.SearchHit, error) {
			if keyword != "report" {
				t.Errorf("keyword = %q, want report", keyword)
			}
			if repoID != "id-docs" {
				t.Errorf("repoID = %q, want id-docs", repoID)
			}
			return []model.SearchHit{{
				RepoID: "id-docs", Path: "/q3/report.pdf", Size: 1536, MTime: 1700000000000,
			}}, nil
		},
	}
	out, err := cTestRun(t, "search", "search", f, map[string]string{"repo": "docs"}, "report")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"REPO", "PATH", "SIZE", "MTIME", "docs", "/q3/report.pdf", "1.5 KB"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if len(f.resolved) != 1 || f.resolved[0] != "docs" {
		t.Errorf("ResolveRepo calls = %v, want [docs]", f.resolved)
	}
}

func TestSearchRepoFillsRepoNameJSON(t *testing.T) {
	f := &fakeC{
		resolveRepoFn: func(context.Context, string) (*model.Repo, error) {
			return &model.Repo{ID: "id-docs", Name: "Docs"}, nil
		},
		searchFn: func(context.Context, string, string) ([]model.SearchHit, error) {
			return []model.SearchHit{{
				RepoID: "id-docs", Path: "/q3/report.pdf", Name: "report.pdf", Size: 1536,
			}}, nil
		},
	}
	out, err := cTestRunWith(t, "search", "search", f, true, "", map[string]string{"repo": "docs"}, "report")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	var hits []model.SearchHit
	if err := json.Unmarshal([]byte(out), &hits); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if len(hits) != 1 || hits[0].Repo != "Docs" {
		t.Errorf("hits = %+v, want one hit with repo_name Docs", hits)
	}
	jqOut, err := cTestRunWith(t, "search", "search", f, false, ".[].repo_name", map[string]string{"repo": "docs"}, "report")
	if err != nil {
		t.Fatalf("jq run: %v", err)
	}
	if strings.TrimSpace(jqOut) != "Docs" {
		t.Errorf("jq repo_name = %q, want Docs", jqOut)
	}
}

func TestSearchUsage(t *testing.T) {
	out, err := cTestRun(t, "search", "search", &fakeC{}, nil)
	cRequireUsage(t, err)
	if out != "" {
		t.Errorf("output = %q, want empty", out)
	}
}

func TestSearchEmpty(t *testing.T) {
	out, err := cTestRun(t, "search", "search", &fakeC{}, nil, "nothing")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if out != "(empty)\n" {
		t.Errorf("output = %q, want (empty)", out)
	}
}

func TestSearchEmptyJQ(t *testing.T) {
	out, err := cTestRunWith(t, "search", "search", &fakeC{}, false, "length", nil, "nothing")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.TrimSpace(out) != "0" {
		t.Errorf("jq output = %q, want 0", out)
	}
}
