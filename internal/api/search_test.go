package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestSearchInRepoOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api/v2.1/search-file/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("repo_id") != "r1" || q.Get("q") != "guide" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": []map[string]any{
				{"path": "/docs/guide.md", "size": 128, "mtime": "2024-01-02T03:04:05+08:00", "type": "file"},
				{"path": "/docs/guides", "size": 0, "mtime": "2024-01-03T00:00:00+08:00", "type": "folder"},
			},
		})
	}))
	hits, err := c.Search(context.Background(), "guide", "r1")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("len = %d", len(hits))
	}
	if hits[0].Name != "guide.md" || hits[0].RepoID != "r1" || hits[0].Size != 128 || hits[0].MTime == 0 {
		t.Errorf("hit[0] = %+v", hits[0])
	}
	if !hits[1].IsDir || hits[1].Name != "guides" {
		t.Errorf("hit[1] = %+v", hits[1])
	}
}

func TestSearchAllReposOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api2/search/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("q") != "report" || q.Get("per_page") != "100" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"total": 1,
			"results": []map[string]any{{
				"repo_id": "r2", "repo_name": "Team", "fullpath": "/2024/report.pdf",
				"name": "report.pdf", "size": 2048, "mtime": 1700000000, "is_dir": false,
			}},
			"has_more": false,
		})
	}))
	hits, err := c.Search(context.Background(), "report", "")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 1 || hits[0].Repo != "Team" || hits[0].Path != "/2024/report.pdf" || hits[0].Size != 2048 {
		t.Errorf("hits = %+v", hits)
	}
}

func TestSearchAllReposPagination(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("page") {
		case "1":
			results := make([]map[string]any, 0, 100)
			for i := 0; i < 100; i++ {
				results = append(results, map[string]any{
					"repo_id": "r1", "fullpath": "/f.txt", "name": "f.txt", "size": 1, "mtime": 1,
				})
			}
			writeJSON(w, http.StatusOK, map[string]any{"total": 101, "results": results, "has_more": true})
		case "2":
			writeJSON(w, http.StatusOK, map[string]any{
				"total":    101,
				"results":  []map[string]any{{"repo_id": "r1", "fullpath": "/last.txt", "name": "last.txt", "size": 1, "mtime": 1}},
				"has_more": false,
			})
		default:
			t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
		}
	}))
	hits, err := c.Search(context.Background(), "f", "")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 101 {
		t.Errorf("len = %d, want 101 (both pages)", len(hits))
	}
}

func TestSearchCrossRepoForbiddenFallback(t *testing.T) {
	var searched []string
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		switch r.URL.Path {
		case "/api2/search/":
			writeJSON(w, http.StatusForbidden, map[string]string{"error_msg": "Permission denied."})
		case "/api2/repos/":
			writeJSON(w, http.StatusOK, []map[string]any{
				{"id": "r1", "name": "Docs"},
				{"id": "r2", "name": "Team"},
			})
		case "/api/v2.1/search-file/":
			repo := r.URL.Query().Get("repo_id")
			searched = append(searched, repo)
			switch repo {
			case "r1":
				writeJSON(w, http.StatusOK, map[string]any{"data": []map[string]any{
					{"path": "/guide.md", "size": 10, "mtime": 1700000000, "type": "file"},
					{"path": "/guide.md", "size": 10, "mtime": 1700000000, "type": "file"},
				}})
			case "r2":
				writeJSON(w, http.StatusOK, map[string]any{"data": []map[string]any{
					{"path": "/guide.md", "size": 20, "mtime": 1700000001, "type": "file"},
				}})
			default:
				t.Errorf("search-file repo_id = %q", repo)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	hits, err := c.Search(context.Background(), "guide", "")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(searched) != 2 {
		t.Fatalf("search-file calls = %v, want both libraries", searched)
	}
	if len(hits) != 2 {
		t.Fatalf("len = %d, want 2 after dedup: %+v", len(hits), hits)
	}
	if hits[0].RepoID != "r1" || hits[0].Repo != "Docs" || hits[0].Path != "/guide.md" {
		t.Errorf("hits[0] = %+v", hits[0])
	}
	if hits[1].RepoID != "r2" || hits[1].Repo != "Team" || hits[1].Size != 20 {
		t.Errorf("hits[1] = %+v", hits[1])
	}
}

func TestSearchCrossRepoErrorDoesNotFallBack(t *testing.T) {
	reposCalled := false
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api2/search/":
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error_msg": "Search not supported."})
		case "/api2/repos/":
			reposCalled = true
			writeJSON(w, http.StatusOK, []map[string]any{})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	_, err := c.Search(context.Background(), "x", "")
	wantError(t, err, http.StatusInternalServerError, "Search not supported.")
	if reposCalled {
		t.Error("fallback ran for a non-403 error")
	}
}

func TestSearchError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error_msg": "Search not supported."})
	}))
	_, err := c.Search(context.Background(), "x", "r1")
	wantError(t, err, http.StatusInternalServerError, "Search not supported.")
}

func TestSearchDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	hits, err := c.Search(context.Background(), "x", "r1")
	if err != nil {
		t.Fatalf("dry-run Search: %v", err)
	}
	if len(hits) != 0 {
		t.Errorf("dry-run hits = %v", hits)
	}
	if got := logBuf.String(); !strings.Contains(got, "[dry-run] GET http://seafile.test/api/v2.1/search-file/") {
		t.Errorf("dry-run log = %q", got)
	}
}
