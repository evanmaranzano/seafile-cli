package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

const fakeCreator = "bob"

func TestFileHistoryOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api/v2.1/repos/r1/file/history/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		if got := q.Get("path"); got != "/docs/a.txt" {
			t.Errorf("path param = %q, want /docs/a.txt", got)
		}
		if got := q.Get("p"); got != "" {
			t.Errorf("unexpected p param %q", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"data": []map[string]any{{
				"commit_id":    "c1",
				"rev_file_id":  "f1",
				"ctime":        "2024-01-02T03:04:05+08:00",
				"size":         1024,
				"creator_name": fakeCreator,
				"description":  "edit",
			}},
			"next_start_commit": false,
		})
	}))
	entries, err := c.FileHistory(context.Background(), "r1", "/docs/a.txt")
	if err != nil {
		t.Fatalf("FileHistory: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len = %d", len(entries))
	}
	e := entries[0]
	if e.CommitID != "c1" || e.RevFileID != "f1" || e.Creator != fakeCreator || e.Desc != "edit" || e.Size != 1024 {
		t.Errorf("entry = %+v", e)
	}
	want, err := time.Parse(time.RFC3339, "2024-01-02T03:04:05+08:00")
	if err != nil {
		t.Fatal(err)
	}
	if e.MTime != want.Unix() {
		t.Errorf("MTime = %d, want %d", e.MTime, want.Unix())
	}
}

func TestFileHistoryPagination(t *testing.T) {
	var requests int
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("limit"); got != "100" {
			t.Errorf("limit = %q", got)
		}
		switch r.URL.Query().Get("commit_id") {
		case "":
			requests++
			writeJSON(w, http.StatusOK, map[string]any{
				"data":              []map[string]any{{"commit_id": "c2", "ctime": "2024-01-02T00:00:00+00:00"}},
				"next_start_commit": "older",
			})
		case "older":
			requests++
			writeJSON(w, http.StatusOK, map[string]any{
				"data":              []map[string]any{{"commit_id": "c1", "ctime": "2024-01-01T00:00:00+00:00"}},
				"next_start_commit": false,
			})
		default:
			t.Errorf("unexpected commit_id %q", r.URL.Query().Get("commit_id"))
		}
	}))
	entries, err := c.FileHistory(context.Background(), "r1", "/docs/a.txt")
	if err != nil {
		t.Fatalf("FileHistory: %v", err)
	}
	if len(entries) != 2 || entries[0].CommitID != "c2" || entries[1].CommitID != "c1" {
		t.Errorf("entries = %+v", entries)
	}
	if requests != 2 {
		t.Errorf("requests = %d, want 2 pages", requests)
	}
}

func TestFileHistoryStopsWhenOlderCommitLacksFile(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("commit_id") {
		case "":
			writeJSON(w, http.StatusOK, map[string]any{
				"data":              []map[string]any{{"commit_id": "c1", "ctime": "2024-01-02T00:00:00+00:00"}},
				"next_start_commit": "predates-file",
			})
		case "predates-file":
			writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "File not found."})
		default:
			t.Errorf("unexpected commit_id %q", r.URL.Query().Get("commit_id"))
		}
	}))
	entries, err := c.FileHistory(context.Background(), "r1", "/docs/a.txt")
	if err != nil {
		t.Fatalf("FileHistory: %v", err)
	}
	if len(entries) != 1 || entries[0].CommitID != "c1" {
		t.Errorf("entries = %+v, want the first page only", entries)
	}
}

func TestFileHistoryError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "File not found"})
	}))
	_, err := c.FileHistory(context.Background(), "r1", "/a.txt")
	wantError(t, err, http.StatusNotFound, "File not found")
}

func TestFileHistoryDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	entries, err := c.FileHistory(context.Background(), "r1", "/a.txt")
	if err != nil {
		t.Fatalf("dry-run FileHistory: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("dry-run entries = %v", entries)
	}
	if got := logBuf.String(); !strings.Contains(got, "[dry-run] GET http://seafile.test/api/v2.1/repos/r1/file/history/") {
		t.Errorf("dry-run log = %q", got)
	}
}
