package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

const repoID1 = "a1b2c3d4-1111-2222-3333-444455556666"
const repoID2 = "b1c2d3e4-1111-2222-3333-444455556666"

func repoListHandler(t *testing.T, repos []map[string]any) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api2/repos/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSON(w, http.StatusOK, repos)
	}
}

func TestListReposOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api2/repos/" || r.URL.Query().Get("type") != "mine" {
			t.Errorf("got %s ?%s", r.URL.Path, r.URL.RawQuery)
		}
		writeJSON(w, http.StatusOK, []map[string]any{{
			"id":         repoID1,
			"name":       "Docs",
			"type":       "repo",
			"owner":      "user@example.com",
			"size":       12,
			"mtime":      1700000000,
			"encrypted":  false,
			"permission": "rw",
		}})
	}))
	repos, err := c.ListRepos(context.Background(), "mine")
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("len = %d", len(repos))
	}
	r := repos[0]
	if r.ID != repoID1 || r.Name != "Docs" || r.Owner != "user@example.com" {
		t.Errorf("repo = %+v", r)
	}
	if r.Modified != 1700000000 {
		t.Errorf("Modified = %d, want mtime 1700000000", r.Modified)
	}
	if r.Permission != "rw" {
		t.Errorf("Permission = %q", r.Permission)
	}
}

func TestListReposError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error_msg": "Token invalid"})
	}))
	_, err := c.ListRepos(context.Background(), "")
	wantError(t, err, http.StatusUnauthorized, "Token invalid")
}

func TestRepoInfoOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api2/repos/"+repoID1+"/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": repoID1, "name": "Docs", "type": "repo", "owner": "self",
			"mtime": 1700000123, "size": 99, "encrypted": true, "permission": "rw",
		})
	}))
	r, err := c.RepoInfo(context.Background(), repoID1)
	if err != nil {
		t.Fatalf("RepoInfo: %v", err)
	}
	if r.ID != repoID1 || !r.Encrypted || r.Modified != 1700000123 {
		t.Errorf("repo = %+v", r)
	}
}

func TestCreateRepoOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodPost || r.URL.Path != "/api2/repos/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		if got := r.PostForm.Get("name"); got != "Notes" {
			t.Errorf("name = %q", got)
		}
		if got := r.PostForm.Get("desc"); got != "scratch" {
			t.Errorf("desc = %q", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"repo_id": "new-repo-id", "repo_name": "Notes", "repo_size": 5,
			"mtime": 1700000200, "encrypted": 1, "email": "user@example.com",
		})
	}))
	r, err := c.CreateRepo(context.Background(), "Notes", "scratch")
	if err != nil {
		t.Fatalf("CreateRepo: %v", err)
	}
	if r.ID != "new-repo-id" || r.Name != "Notes" || !r.Encrypted || r.Owner != "user@example.com" {
		t.Errorf("repo = %+v", r)
	}
}

func TestRenameRepoOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodPost || r.URL.Path != "/api2/repos/"+repoID1+"/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("op"); got != "rename" {
			t.Errorf("op = %q", got)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		if got := r.PostForm.Get("repo_name"); got != "Renamed" {
			t.Errorf("repo_name = %q", got)
		}
		writeJSON(w, http.StatusOK, "success")
	}))
	if err := c.RenameRepo(context.Background(), repoID1, "Renamed"); err != nil {
		t.Fatalf("RenameRepo: %v", err)
	}
}

func TestDeleteRepoOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodDelete || r.URL.Path != "/api2/repos/"+repoID1+"/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		writeJSON(w, http.StatusOK, "success")
	}))
	if err := c.DeleteRepo(context.Background(), repoID1); err != nil {
		t.Fatalf("DeleteRepo: %v", err)
	}
}

func TestDeleteRepoError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "Library not found."})
	}))
	wantError(t, c.DeleteRepo(context.Background(), repoID1), http.StatusNotFound, "Library not found.")
}

func TestResolveRepoByID(t *testing.T) {
	c, _ := newTestClient(t, repoListHandler(t, []map[string]any{
		{"id": repoID1, "name": "Docs", "type": "repo", "permission": "rw"},
		{"id": repoID2, "name": "Photos", "type": "repo", "permission": "rw"},
	}))
	r, err := c.ResolveRepo(context.Background(), repoID2)
	if err != nil {
		t.Fatalf("ResolveRepo: %v", err)
	}
	if r.ID != repoID2 || r.Name != "Photos" {
		t.Errorf("repo = %+v", r)
	}
}

func TestResolveRepoNameCaseInsensitive(t *testing.T) {
	c, _ := newTestClient(t, repoListHandler(t, []map[string]any{
		{"id": repoID1, "name": "Docs", "type": "repo"},
		{"id": repoID2, "name": "Photos", "type": "repo"},
	}))
	r, err := c.ResolveRepo(context.Background(), "dOcS")
	if err != nil {
		t.Fatalf("ResolveRepo: %v", err)
	}
	if r.ID != repoID1 {
		t.Errorf("resolved %s, want %s", r.ID, repoID1)
	}
}

func TestListReposDeduplicatesByID(t *testing.T) {
	c, _ := newTestClient(t, repoListHandler(t, []map[string]any{
		{"id": repoID1, "name": "LibraryA", "type": "repo"},
		{"id": repoID1, "name": "LibraryA", "type": "grepo"},
		{"id": repoID2, "name": "Photos", "type": "repo"},
	}))
	repos, err := c.ListRepos(context.Background(), "")
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("len = %d, want 2 after dedup: %+v", len(repos), repos)
	}
	if repos[0].ID != repoID1 || repos[0].Type != "repo" {
		t.Errorf("repos[0] = %+v, want first listing of the duplicated ID", repos[0])
	}
}

func TestResolveRepoDuplicateListings(t *testing.T) {
	c, _ := newTestClient(t, repoListHandler(t, []map[string]any{
		{"id": repoID1, "name": "LibraryA", "type": "repo"},
		{"id": repoID1, "name": "LibraryA", "type": "grepo"},
	}))
	r, err := c.ResolveRepo(context.Background(), "LibraryA")
	if err != nil {
		t.Fatalf("ResolveRepo: %v", err)
	}
	if r.ID != repoID1 {
		t.Errorf("resolved %s, want %s", r.ID, repoID1)
	}
}

func TestResolveRepoAmbiguousSubstring(t *testing.T) {
	c, _ := newTestClient(t, repoListHandler(t, []map[string]any{
		{"id": repoID1, "name": "Docs", "type": "repo"},
		{"id": repoID2, "name": "Docs Archive", "type": "repo"},
	}))
	_, err := c.ResolveRepo(context.Background(), "doc")
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("error = %v, want ambiguity", err)
	}
	for _, want := range []string{"Docs (" + repoID1 + ")", "Docs Archive (" + repoID2 + ")"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing candidate %q", err, want)
		}
	}
}

func TestResolveRepoDuplicateExactName(t *testing.T) {
	c, _ := newTestClient(t, repoListHandler(t, []map[string]any{
		{"id": repoID1, "name": "Docs", "type": "repo"},
		{"id": repoID2, "name": "Docs", "type": "repo"},
	}))
	_, err := c.ResolveRepo(context.Background(), "Docs")
	if err == nil || !strings.Contains(err.Error(), "matches multiple") {
		t.Fatalf("error = %v, want multiple-match error", err)
	}
}

func TestResolveRepoNotFound(t *testing.T) {
	c, _ := newTestClient(t, repoListHandler(t, []map[string]any{
		{"id": repoID1, "name": "Docs", "type": "repo"},
	}))
	_, err := c.ResolveRepo(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected not-found error")
	}
	if !strings.Contains(err.Error(), "not found") || !strings.Contains(err.Error(), "Docs ("+repoID1+")") {
		t.Errorf("error = %v, want not-found with candidates", err)
	}
}

func TestListReposBadRequest(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error_msg": "type invalid."})
	}))
	_, err := c.ListRepos(context.Background(), "bogus")
	wantError(t, err, http.StatusBadRequest, "type invalid.")
}

func TestResolveRepoDryRunPlaceholder(t *testing.T) {
	c, logBuf := newDryClient(t)
	repo, err := c.ResolveRepo(context.Background(), "Docs")
	if err != nil {
		t.Fatalf("dry-run ResolveRepo: %v", err)
	}
	if repo.ID != "Docs" || repo.Name != "Docs" {
		t.Errorf("placeholder repo = %+v", repo)
	}
	if _, err := c.RepoInfo(context.Background(), repo.ID); err != nil {
		t.Fatalf("dry-run RepoInfo: %v", err)
	}
	log := logBuf.String()
	if !strings.Contains(log, "[dry-run] GET http://seafile.test/api2/repos/") ||
		!strings.Contains(log, "[dry-run] GET http://seafile.test/api2/repos/Docs/") {
		t.Errorf("dry-run log = %q", log)
	}
}

func TestReposDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	repos, err := c.ListRepos(context.Background(), "")
	if err != nil {
		t.Fatalf("dry-run ListRepos: %v", err)
	}
	if len(repos) != 0 {
		t.Errorf("dry-run repos = %v", repos)
	}
	if got := logBuf.String(); !strings.Contains(got, "[dry-run] GET http://seafile.test/api2/repos/") {
		t.Errorf("dry-run log = %q", got)
	}
}
