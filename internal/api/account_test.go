package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAccountInfoOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api2/account/info/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"email":       "user@example.com",
			"name":        "Alice",
			"usage":       1048576,
			"total":       10737418240,
			"institution": "ACME",
		})
	}))
	acct, err := c.AccountInfo(context.Background())
	if err != nil {
		t.Fatalf("AccountInfo: %v", err)
	}
	if acct.Email != "user@example.com" || acct.Name != "Alice" || acct.Institution != "ACME" {
		t.Errorf("account = %+v", acct)
	}
	if acct.Usage != 1048576 || acct.Total != 10737418240 {
		t.Errorf("quota fields = %d/%d", acct.Usage, acct.Total)
	}
}

func TestQuotaOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"usage": 7, "total": 70})
	}))
	q, err := c.Quota(context.Background())
	if err != nil {
		t.Fatalf("Quota: %v", err)
	}
	if q.Usage != 7 || q.Total != 70 {
		t.Errorf("quota = %+v", q)
	}
}

func TestAccountInfoError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error_msg": "Token invalid"})
	}))
	_, err := c.AccountInfo(context.Background())
	wantError(t, err, http.StatusUnauthorized, "Token invalid")
}

func TestListStarredOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api/v2.1/starred-items/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"starred_item_list": []map[string]any{
				{
					"repo_id":   "r1",
					"repo_name": "Docs",
					"path":      "/guide.md",
					"obj_name":  "guide.md",
					"is_dir":    false,
					"mtime":     "2024-01-02T03:04:05+08:00",
				},
			},
		})
	}))
	items, err := c.ListStarred(context.Background())
	if err != nil {
		t.Fatalf("ListStarred: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d", len(items))
	}
	it := items[0]
	if it.RepoID != "r1" || it.Repo != "Docs" || it.Path != "/guide.md" || it.IsDir {
		t.Errorf("item = %+v", it)
	}
	if it.MTime == 0 {
		t.Errorf("MTime not parsed from ISO timestamp")
	}
}

func TestStarAndUnstar(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api/v2.1/starred-items/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		switch r.Method {
		case http.MethodPost:
			var body struct {
				RepoID string `json:"repo_id"`
				Path   string `json:"path"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode star body: %v", err)
			}
			if body.RepoID != "r1" || body.Path != "/a.txt" {
				t.Errorf("star body = %+v", body)
			}
		case http.MethodDelete:
			if got := r.URL.Query().Get("repo_id"); got != "r1" {
				t.Errorf("repo_id = %q", got)
			}
			if got := r.URL.Query().Get("path"); got != "/a.txt" {
				t.Errorf("path = %q", got)
			}
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
		writeJSON(w, http.StatusOK, "success")
	}))
	if err := c.Star(context.Background(), "r1", "a.txt"); err != nil {
		t.Fatalf("Star: %v", err)
	}
	if err := c.Unstar(context.Background(), "r1", "/a.txt"); err != nil {
		t.Fatalf("Unstar: %v", err)
	}
}

func TestStarError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error_msg": "Permission denied."})
	}))
	wantError(t, c.Star(context.Background(), "r1", "/a.txt"), http.StatusForbidden, "Permission denied.")
}

func TestAccountDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	acct, err := c.AccountInfo(context.Background())
	if err != nil {
		t.Fatalf("dry-run AccountInfo: %v", err)
	}
	if acct == nil || acct.Email != "" {
		t.Errorf("dry-run account = %+v", acct)
	}
	q, err := c.Quota(context.Background())
	if err != nil || q == nil {
		t.Fatalf("dry-run Quota: %v", err)
	}
	if err := c.Star(context.Background(), "r1", "/a.txt"); err != nil {
		t.Fatalf("dry-run Star: %v", err)
	}
	if err := c.Unstar(context.Background(), "r1", "/a.txt"); err != nil {
		t.Fatalf("dry-run Unstar: %v", err)
	}
	log := logBuf.String()
	for _, want := range []string{
		"[dry-run] GET http://seafile.test/api2/account/info/",
		"[dry-run] POST http://seafile.test/api/v2.1/starred-items/",
		"[dry-run] DELETE http://seafile.test/api/v2.1/starred-items/",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("dry-run log missing %q; log=%q", want, log)
		}
	}
}
