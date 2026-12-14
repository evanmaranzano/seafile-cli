package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestTrashListOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api/v2.1/repos/r1/trash/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("path"); got != "/" {
			t.Errorf("path query = %q", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": []map[string]any{
				{
					"parent_dir": "/docs", "obj_name": "a.txt", "deleted_time": "2024-01-02T03:04:05+00:00",
					"is_dir": false, "size": 7, "obj_id": "o1", "commit_id": "c1",
				},
				{
					"parent_dir": "/", "obj_name": "old", "deleted_time": "2024-01-03T00:00:00+00:00",
					"is_dir": true, "size": "", "obj_id": "o2", "commit_id": "c2",
				},
			},
			"more":      false,
			"scan_stat": nil,
		})
	}))
	entries, err := c.TrashList(context.Background(), "r1")
	if err != nil {
		t.Fatalf("TrashList: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len = %d", len(entries))
	}
	if entries[0].Path != "/docs/a.txt" || entries[0].Name != "a.txt" || entries[0].Size != 7 {
		t.Errorf("entry[0] = %+v", entries[0])
	}
	if entries[1].Path != "/old" || !entries[1].IsDir || entries[1].Size != 0 {
		t.Errorf("entry[1] = %+v", entries[1])
	}
	if entries[0].MTime == 0 {
		t.Errorf("MTime not parsed")
	}
}

func TestTrashListPagination(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("scan_stat"); got == "" {
			writeJSON(w, http.StatusOK, map[string]any{
				"data": []map[string]any{{
					"parent_dir": "/", "obj_name": "one", "is_dir": false, "size": 1,
					"deleted_time": "2024-01-01T00:00:00+00:00", "commit_id": "c1",
				}},
				"more":      true,
				"scan_stat": "s1",
			})
			return
		}
		if got := r.URL.Query().Get("scan_stat"); got != "s1" {
			t.Errorf("scan_stat = %q", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": []map[string]any{{
				"parent_dir": "/", "obj_name": "two", "is_dir": false, "size": 2,
				"deleted_time": "2024-01-02T00:00:00+00:00", "commit_id": "c2",
			}},
			"more":      false,
			"scan_stat": nil,
		})
	}))
	entries, err := c.TrashList(context.Background(), "r1")
	if err != nil {
		t.Fatalf("TrashList: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len = %d, want 2", len(entries))
	}
}

func TestTrashRestoreOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		switch {
		case r.URL.Path == "/api/v2.1/repos/r1/trash/" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{
				"data": []map[string]any{{
					"parent_dir": "/docs", "obj_name": "a.txt", "is_dir": false, "size": 7,
					"deleted_time": "2024-01-02T00:00:00+00:00", "commit_id": "c9",
				}},
				"more": false, "scan_stat": nil,
			})
		case r.URL.Path == "/api/v2.1/repos/r1/trash/revert-dirents/" && r.Method == http.MethodPost:
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			if got := r.PostForm.Get("path"); got != "/docs/a.txt" {
				t.Errorf("path = %q", got)
			}
			if got := r.PostForm.Get("commit_id"); got != "c9" {
				t.Errorf("commit_id = %q", got)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"success": []map[string]string{{"path": "/docs/a.txt"}},
				"failed":  []any{},
			})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	if err := c.TrashRestore(context.Background(), "r1", "/docs/a.txt"); err != nil {
		t.Fatalf("TrashRestore: %v", err)
	}
}

func TestTrashRestoreNotFound(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"data": []any{}, "more": false, "scan_stat": nil})
	}))
	err := c.TrashRestore(context.Background(), "r1", "/docs/a.txt")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error = %v, want not-found", err)
	}
}

func TestTrashRestoreFailed(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, map[string]any{
				"data": []map[string]any{{
					"parent_dir": "/", "obj_name": "a.txt", "is_dir": false, "size": 1,
					"deleted_time": "2024-01-02T00:00:00+00:00", "commit_id": "c1",
				}},
				"more": false, "scan_stat": nil,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": []any{},
			"failed":  []map[string]string{{"path": "/a.txt", "error_msg": "Permission denied."}},
		})
	}))
	err := c.TrashRestore(context.Background(), "r1", "/a.txt")
	if err == nil || !strings.Contains(err.Error(), "Permission denied.") {
		t.Fatalf("error = %v", err)
	}
}

func TestTrashCleanOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodDelete || r.URL.Path != "/api/v2.1/repos/r1/trash/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		var body map[string]int
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body["keep_days"] != 0 {
			t.Errorf("keep_days = %d", body["keep_days"])
		}
		writeJSON(w, http.StatusOK, "success")
	}))
	if err := c.TrashClean(context.Background(), "r1"); err != nil {
		t.Fatalf("TrashClean: %v", err)
	}
}

func TestTrashErrorMapping(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error_msg": "Permission denied."})
	}))
	_, err := c.TrashList(context.Background(), "r1")
	wantError(t, err, http.StatusForbidden, "Permission denied.")
}

func TestTrashDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	entries, err := c.TrashList(context.Background(), "r1")
	if err != nil {
		t.Fatalf("dry-run TrashList: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("dry-run entries = %v", entries)
	}
	if err := c.TrashRestore(context.Background(), "r1", "/docs/a.txt"); err != nil {
		t.Fatalf("dry-run TrashRestore: %v", err)
	}
	if err := c.TrashClean(context.Background(), "r1"); err != nil {
		t.Fatalf("dry-run TrashClean: %v", err)
	}
	log := logBuf.String()
	for _, want := range []string{
		"[dry-run] GET http://seafile.test/api/v2.1/repos/r1/trash/",
		"[dry-run] POST http://seafile.test/api/v2.1/repos/r1/trash/revert-dirents/",
		"[dry-run] DELETE http://seafile.test/api/v2.1/repos/r1/trash/",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("dry-run log missing %q; log=%q", want, log)
		}
	}
}
