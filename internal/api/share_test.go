package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestListShareLinksOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api/v2.1/share-links/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("repo_id") != "r1" || q.Get("path") != "/docs" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		if q.Get("page") != "1" || q.Get("per_page") != "100" {
			t.Errorf("paging = page %q per_page %q", q.Get("page"), q.Get("per_page"))
		}
		writeJSON(w, http.StatusOK, []map[string]any{
			{
				"token": "t1", "link": "http://seafile.test/s/t1", "obj_name": "sub",
				"path": "/docs/sub", "repo_id": "r1", "is_dir": true,
				"expire_date": "2099-01-01T00:00:00+00:00", "passwd": "1234",
				"view_cnt": 5, "ctime": "2024-01-01T00:00:00+00:00",
			},
			{
				"token": "t2", "link": "http://seafile.test/s/t2", "obj_name": "a.txt",
				"path": "/docs/a.txt", "repo_id": "r1", "is_dir": false,
				"expire_date": "", "passwd": "",
				"view_cnt": 0, "ctime": "2024-01-02T00:00:00+00:00",
			},
		})
	}))
	links, err := c.ListShareLinks(context.Background(), "r1", "/docs")
	if err != nil {
		t.Fatalf("ListShareLinks: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("len = %d", len(links))
	}
	dir := links[0]
	if dir.Type != "dir" || !dir.HasPassword || dir.Name != "sub" || dir.ExpireDays <= 0 {
		t.Errorf("dir link = %+v", dir)
	}
	file := links[1]
	if file.Type != "file" || file.HasPassword || file.ExpireDays != 0 {
		t.Errorf("file link = %+v", file)
	}
}

func TestGetShareLinkOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodGet || r.URL.Path != "/api/v2.1/share-links/tok9/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"token": "tok9", "link": "http://seafile.test/s/tok9", "obj_name": "a.txt",
			"path": "/docs/a.txt", "repo_id": "r1", "is_dir": false,
			"expire_date": "", "passwd": "", "view_cnt": 3,
			"ctime": "2024-01-02T00:00:00+00:00",
		})
	}))
	link, err := c.GetShareLink(context.Background(), "tok9")
	if err != nil {
		t.Fatalf("GetShareLink: %v", err)
	}
	if link.Token != "tok9" || link.Link != "http://seafile.test/s/tok9" ||
		link.Type != "file" || link.HasPassword || link.ViewCnt != 3 {
		t.Errorf("link = %+v", link)
	}
}

func TestGetShareLinkNotFound(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "Share link not found."})
	}))
	_, err := c.GetShareLink(context.Background(), "missing")
	wantError(t, err, http.StatusNotFound, "Share link not found.")
}

func TestCreateShareLinkOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodPost || r.URL.Path != "/api/v2.1/share-links/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			RepoID      string          `json:"repo_id"`
			Path        string          `json:"path"`
			ExpireDays  int             `json:"expire_days"`
			Passwd      string          `json:"passwd"`
			Permissions map[string]bool `json:"permissions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.RepoID != "r1" || body.Path != "/docs/a.txt" || body.ExpireDays != 7 {
			t.Errorf("body = %+v", body)
		}
		if body.Passwd != "s3cret" || !body.Permissions["can_download"] {
			t.Errorf("body = %+v", body)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"token": "newtok", "link": "http://seafile.test/s/newtok", "obj_name": "a.txt",
			"path": "/docs/a.txt", "repo_id": "r1", "is_dir": false,
			"expire_date": "2099-01-01T00:00:00+00:00", "passwd": "s3cret",
			"view_cnt": 0, "ctime": "2024-01-01T00:00:00+00:00",
		})
	}))
	link, err := c.CreateShareLink(context.Background(), "r1", "docs/a.txt", ShareOpts{
		ExpireDays:  7,
		Password:    "s3cret",
		Permissions: map[string]bool{"can_download": true, "can_edit": false, "can_upload": false},
	})
	if err != nil {
		t.Fatalf("CreateShareLink: %v", err)
	}
	if link.Token != "newtok" || link.Type != "file" || !link.HasPassword {
		t.Errorf("link = %+v", link)
	}
}

func TestDeleteShareLinkOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodDelete || r.URL.Path != "/api/v2.1/share-links/abc123/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		writeJSON(w, http.StatusOK, "success")
	}))
	if err := c.DeleteShareLink(context.Background(), "abc123"); err != nil {
		t.Fatalf("DeleteShareLink: %v", err)
	}
}

func TestShareErrorMapping(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error_msg": "Permission denied."})
	}))
	_, err := c.ListShareLinks(context.Background(), "", "")
	wantError(t, err, http.StatusForbidden, "Permission denied.")
}

func TestShareDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	links, err := c.ListShareLinks(context.Background(), "r1", "")
	if err != nil {
		t.Fatalf("dry-run ListShareLinks: %v", err)
	}
	if len(links) != 0 {
		t.Errorf("dry-run links = %v", links)
	}
	link, err := c.CreateShareLink(context.Background(), "r1", "/a.txt", ShareOpts{ExpireDays: 3, Password: "x"})
	if err != nil {
		t.Fatalf("dry-run CreateShareLink: %v", err)
	}
	if link == nil {
		t.Fatal("dry-run CreateShareLink returned nil")
	}
	if got := logBuf.String(); !strings.Contains(got, "[dry-run] GET http://seafile.test/api/v2.1/share-links/") ||
		!strings.Contains(got, "[dry-run] POST http://seafile.test/api/v2.1/share-links/") {
		t.Errorf("dry-run log = %q", got)
	}
}
