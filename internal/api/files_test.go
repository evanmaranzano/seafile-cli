package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListDirOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api2/repos/r1/dir/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("p"); got != "/docs" {
			t.Errorf("p = %q", got)
		}
		if got := r.URL.Query().Get("recursive"); got != "0" {
			t.Errorf("recursive = %q", got)
		}
		writeJSON(w, http.StatusOK, []map[string]any{{
			"type": "file", "name": "a.txt", "size": 3, "mtime": 1700000000,
			"id": "f1", "permission": "rw",
		}})
	}))
	entries, err := c.ListDir(context.Background(), "r1", "/docs", false)
	if err != nil {
		t.Fatalf("ListDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "a.txt" || entries[0].MTime != 1700000000 {
		t.Errorf("entries = %+v", entries)
	}
}

func TestListDirRecursive(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("recursive"); got != "1" {
			t.Errorf("recursive = %q, want 1", got)
		}
		writeJSON(w, http.StatusOK, []map[string]any{})
	}))
	if _, err := c.ListDir(context.Background(), "r1", "", true); err != nil {
		t.Fatalf("ListDir: %v", err)
	}
}

func TestListDirError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "Folder /nope not found."})
	}))
	_, err := c.ListDir(context.Background(), "r1", "/nope", false)
	wantError(t, err, http.StatusNotFound, "Folder /nope not found.")
}

func TestFileMetaOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.URL.Path != "/api2/repos/r1/file/detail/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("p"); got != "/docs/a.txt" {
			t.Errorf("p = %q", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"type": "file", "id": "f1", "name": "a.txt", "size": 42, "mtime": 1700000001,
		})
	}))
	meta, err := c.FileMeta(context.Background(), "r1", "/docs/a.txt")
	if err != nil {
		t.Fatalf("FileMeta: %v", err)
	}
	if meta.Name != "a.txt" || meta.Size != 42 || meta.RepoID != "r1" || meta.Path != "/docs/a.txt" {
		t.Errorf("meta = %+v", meta)
	}
}

func TestFileMetaNotFound(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "File /a.txt not found."})
	}))
	_, err := c.FileMeta(context.Background(), "r1", "/a.txt")
	wantError(t, err, http.StatusNotFound, "File /a.txt not found.")
}

func TestDownloadOK(t *testing.T) {
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/file/", func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if got := r.URL.Query().Get("dl"); got != "1" {
			t.Errorf("dl = %q", got)
		}
		writeJSON(w, http.StatusOK, srvURL+"/seafhttp/files/tok/a.txt")
	})
	mux.HandleFunc("/seafhttp/files/tok/a.txt", func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r) // same origin as the API
		_, _ = w.Write([]byte("downloaded bytes"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	var out bytes.Buffer
	if err := c.Download(context.Background(), "r1", "/a.txt", &out); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if out.String() != "downloaded bytes" {
		t.Errorf("body = %q", out.String())
	}
}

func TestDownloadFollowsRedirect(t *testing.T) {
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/file/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, srvURL+"/seafhttp/files/tok/a.txt")
	})
	mux.HandleFunc("/seafhttp/files/tok/a.txt", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srvURL+"/blob", http.StatusFound)
	})
	mux.HandleFunc("/blob", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("redirected body"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	var out bytes.Buffer
	if err := c.Download(context.Background(), "r1", "/a.txt", &out); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if out.String() != "redirected body" {
		t.Errorf("body = %q", out.String())
	}
}

func TestDownloadAPIRedirect(t *testing.T) {
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/file/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srvURL+"/seafhttp/files/redirtok/a.txt", http.StatusFound)
	})
	mux.HandleFunc("/seafhttp/files/redirtok/a.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("from api redirect"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	var out bytes.Buffer
	if err := c.Download(context.Background(), "r1", "/a.txt", &out); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if out.String() != "from api redirect" {
		t.Errorf("body = %q", out.String())
	}
}

func TestDownloadRawBody(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("raw content"))
	}))
	var out bytes.Buffer
	if err := c.Download(context.Background(), "r1", "/a.bin", &out); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if out.String() != "raw content" {
		t.Errorf("body = %q", out.String())
	}
}

func TestDownloadQuotedRawBody(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(`"quoted text, not a link"`))
	}))
	var out bytes.Buffer
	if err := c.Download(context.Background(), "r1", "/a.txt", &out); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if out.String() != `"quoted text, not a link"` {
		t.Errorf("body = %q", out.String())
	}
}

func TestCrossOriginFileServerGetsNoToken(t *testing.T) {
	fsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("cross-origin file server received account token %q", got)
		}
		_, _ = w.Write([]byte("cross-origin body"))
	}))
	t.Cleanup(fsSrv.Close)

	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		writeJSON(w, http.StatusOK, fsSrv.URL+"/seafhttp/files/crosstok/a.txt")
	}))
	t.Cleanup(apiSrv.Close)

	c := New(Options{Server: apiSrv.URL, Token: testToken}).(*Client)
	var out bytes.Buffer
	if err := c.Download(context.Background(), "r1", "/a.txt", &out); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if out.String() != "cross-origin body" {
		t.Errorf("body = %q", out.String())
	}
}

func TestDownloadDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	var out bytes.Buffer
	if err := c.Download(context.Background(), "r1", "/a.txt", &out); err != nil {
		t.Fatalf("dry-run Download: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("dry-run wrote %d bytes", out.Len())
	}
	if got := logBuf.String(); !strings.Contains(got, "[dry-run] GET http://seafile.test/api2/repos/r1/file/") {
		t.Errorf("dry-run log = %q", got)
	}
}

func TestUploadOK(t *testing.T) {
	var srvURL string
	var sawFile bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/upload-link/", func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if got := r.URL.Query().Get("p"); got != "/docs" {
			t.Errorf("upload-link p = %q", got)
		}
		writeJSON(w, http.StatusOK, srvURL+"/seafhttp/upload-api/tok")
	})
	mux.HandleFunc("/seafhttp/upload-api/tok", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("upload method = %s", r.Method)
		}
		authOK(t, r) // same origin as the API
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		if got := r.FormValue("parent_dir"); got != "/docs" {
			t.Errorf("parent_dir = %q", got)
		}
		if got := r.FormValue("relative_path"); got != "" {
			t.Errorf("relative_path = %q, want empty for a single-file upload", got)
		}
		if got := r.FormValue("replace"); got != "1" {
			t.Errorf("replace = %q", got)
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("FormFile(file): %v", err)
		}
		defer f.Close()
		if hdr.Filename != "a.txt" {
			t.Errorf("filename = %q", hdr.Filename)
		}
		content, err := io.ReadAll(f)
		if err != nil {
			t.Fatalf("read uploaded file: %v", err)
		}
		if string(content) != "hello upload" {
			t.Errorf("content = %q", content)
		}
		sawFile = true
		writeJSON(w, http.StatusOK, "200")
	})
	mux.HandleFunc("/api2/repos/r1/file/detail/", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("p"); got != "/docs/a.txt" {
			t.Errorf("detail p = %q", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"type": "file", "id": "f9", "name": "a.txt", "size": 12, "mtime": 1700000002,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	local := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(local, []byte("hello upload"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := c.Upload(context.Background(), "r1", "/docs", local, true)
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if !sawFile {
		t.Error("upload POST did not reach the file server")
	}
	if meta.Name != "a.txt" || meta.ID != "f9" || meta.Path != "/docs/a.txt" {
		t.Errorf("meta = %+v", meta)
	}
}

func TestUploadFollowsRedirect(t *testing.T) {
	var srvURL string
	var posts int
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/upload-link/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, srvURL+"/upload-start")
	})
	mux.HandleFunc("/upload-start", func(w http.ResponseWriter, r *http.Request) {
		posts++
		http.Redirect(w, r, srvURL+"/upload-final", http.StatusPermanentRedirect)
	})
	mux.HandleFunc("/upload-final", func(w http.ResponseWriter, r *http.Request) {
		posts++
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		if got := r.FormValue("replace"); got != "0" {
			t.Errorf("replace = %q, want 0", got)
		}
		writeJSON(w, http.StatusOK, "200")
	})
	mux.HandleFunc("/api2/repos/r1/file/detail/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"name": "a.txt"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	local := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(local, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Upload(context.Background(), "r1", "/", local, false); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if posts != 2 {
		t.Errorf("upload POST reached %d handlers, want 2 (redirect followed)", posts)
	}
}

func TestUploadFollows301(t *testing.T) {
	var srvURL string
	var posts int
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/upload-link/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, srvURL+"/upload-301-start")
	})
	mux.HandleFunc("/upload-301-start", func(w http.ResponseWriter, r *http.Request) {
		posts++
		http.Redirect(w, r, srvURL+"/upload-301-final", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/upload-301-final", func(w http.ResponseWriter, r *http.Request) {
		posts++
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		if got := r.FormValue("relative_path"); got != "" {
			t.Errorf("relative_path = %q, want empty for a single-file upload", got)
		}
		writeJSON(w, http.StatusOK, "200")
	})
	mux.HandleFunc("/api2/repos/r1/file/detail/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"name": "a.txt"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	local := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(local, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Upload(context.Background(), "r1", "/", local, false); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if posts != 2 {
		t.Errorf("upload POST reached %d handlers, want 2 (301 followed with POST)", posts)
	}
}

func TestUploadUsesServerRenamedName(t *testing.T) {
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/upload-link/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, srvURL+"/seafhttp/upload-api/tok")
	})
	mux.HandleFunc("/seafhttp/upload-api/tok", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("ret-json"); got != "1" {
			t.Errorf("upload query ret-json = %q, want 1", got)
		}
		writeJSON(w, http.StatusOK, []map[string]any{
			{"name": "a (1).txt", "id": "f2", "size": 3},
		})
	})
	mux.HandleFunc("/api2/repos/r1/file/detail/", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("p"); got != "/docs/a (1).txt" {
			t.Errorf("detail p = %q, want the server-renamed path", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"type": "file", "id": "f2", "name": "a (1).txt", "size": 3,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	local := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(local, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := c.Upload(context.Background(), "r1", "/docs", local, false)
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if meta == nil || meta.Name != "a (1).txt" || meta.Path != "/docs/a (1).txt" {
		t.Errorf("meta = %+v, want the server-renamed name", meta)
	}
}

func TestUploadKeepsNameWithoutRetJSON(t *testing.T) {
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/upload-link/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, srvURL+"/seafhttp/upload-api/tok?token=x")
	})
	mux.HandleFunc("/seafhttp/upload-api/tok", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("token"); got != "x" {
			t.Errorf("upload link query token = %q, want preserved", got)
		}
		writeJSON(w, http.StatusOK, "84b7aca5")
	})
	mux.HandleFunc("/api2/repos/r1/file/detail/", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("p"); got != "/docs/a.txt" {
			t.Errorf("detail p = %q, want requested name", got)
		}
		writeJSON(w, http.StatusOK, map[string]any{"type": "file", "id": "f1", "name": "a.txt", "size": 3})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	c := New(Options{Server: srv.URL, Token: testToken}).(*Client)

	local := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(local, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := c.Upload(context.Background(), "r1", "/docs", local, false)
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if meta == nil || meta.Name != "a.txt" {
		t.Errorf("meta = %+v, want a.txt", meta)
	}
}

func TestUploadDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	meta, err := c.Upload(context.Background(), "r1", "/docs", filepath.Join(t.TempDir(), "missing.bin"), true)
	if err != nil {
		t.Fatalf("dry-run Upload: %v", err)
	}
	if meta == nil {
		t.Fatal("dry-run Upload returned nil meta")
	}
	log := logBuf.String()
	if !strings.Contains(log, "[dry-run] GET http://seafile.test/api2/repos/r1/upload-link/") {
		t.Errorf("missing upload-link line in %q", log)
	}
	if !strings.Contains(log, "[dry-run] POST http://seafile.test/seafhttp/upload-api/***") {
		t.Errorf("missing dry-run upload POST line in %q", log)
	}
	if !strings.Contains(log, "[dry-run] GET http://seafile.test/api2/repos/r1/file/detail/") {
		t.Errorf("missing metadata line in %q", log)
	}
}

func TestMkdirOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodPost || r.URL.Path != "/api2/repos/r1/dir/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("p"); got != "/a/b" {
			t.Errorf("p = %q", got)
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		if got := r.PostForm.Get("operation"); got != "mkdir" {
			t.Errorf("operation = %q", got)
		}
		if got := r.PostForm.Get("create_parents"); got != "true" {
			t.Errorf("create_parents = %q", got)
		}
		writeJSON(w, http.StatusCreated, map[string]string{"id": "d1"})
	}))
	if err := c.Mkdir(context.Background(), "r1", "/a/b"); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
}

func TestRemoveDirOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodDelete || r.URL.Path != "/api2/repos/r1/dir/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("p"); got != "/a/b" {
			t.Errorf("p = %q", got)
		}
		writeJSON(w, http.StatusOK, "success")
	}))
	if err := c.RemoveDir(context.Background(), "r1", "/a/b"); err != nil {
		t.Fatalf("RemoveDir: %v", err)
	}
}

func TestRemoveFileOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodDelete || r.URL.Path != "/api2/repos/r1/file/" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("p"); got != "/a.txt" {
			t.Errorf("p = %q", got)
		}
		writeJSON(w, http.StatusOK, "success")
	}))
	if err := c.RemoveFile(context.Background(), "r1", "/a.txt"); err != nil {
		t.Fatalf("RemoveFile: %v", err)
	}
}

func TestRenameFileOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		switch {
		case r.URL.Path == "/api2/repos/r1/file/detail/":
			writeJSON(w, http.StatusOK, map[string]any{"name": "a.txt"})
		case r.URL.Path == "/api2/repos/r1/file/" && r.Method == http.MethodPost:
			if got := r.URL.Query().Get("p"); got != "/docs/a.txt" {
				t.Errorf("p = %q", got)
			}
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			if r.PostForm.Get("operation") != "rename" || r.PostForm.Get("newname") != "b.txt" {
				t.Errorf("form = %v", r.PostForm)
			}
			w.Header().Set("Location", "/api2/repos/r1/file/?p=/docs/b.txt")
			w.WriteHeader(http.StatusMovedPermanently)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	if err := c.Rename(context.Background(), "r1", "/docs/a.txt", "b.txt"); err != nil {
		t.Fatalf("Rename file: %v", err)
	}
}

func TestRenameDirOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		switch {
		case r.URL.Path == "/api2/repos/r1/file/detail/":
			writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "File not found."})
		case r.URL.Path == "/api2/repos/r1/dir/" && r.Method == http.MethodPost:
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			if r.PostForm.Get("operation") != "rename" || r.PostForm.Get("newname") != "newdocs" {
				t.Errorf("form = %v", r.PostForm)
			}
			writeJSON(w, http.StatusOK, "success")
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	if err := c.Rename(context.Background(), "r1", "/docs", "newdocs"); err != nil {
		t.Fatalf("Rename dir: %v", err)
	}
}

func TestMoveFileOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		switch {
		case r.URL.Path == "/api2/repos/r1/file/detail/":
			writeJSON(w, http.StatusOK, map[string]any{"name": "a.txt"})
		case r.URL.Path == "/api2/repos/r1/file/" && r.Method == http.MethodPost:
			if err := r.ParseForm(); err != nil {
				t.Errorf("ParseForm: %v", err)
			}
			if r.PostForm.Get("operation") != "move" ||
				r.PostForm.Get("dst_repo") != "r1" ||
				r.PostForm.Get("dst_dir") != "/archive" {
				t.Errorf("form = %v", r.PostForm)
			}
			w.Header().Set("Location", "/api2/repos/r1/dir/?p=/archive")
			w.WriteHeader(http.StatusMovedPermanently)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	if err := c.Move(context.Background(), "r1", "/docs/a.txt", "/archive"); err != nil {
		t.Fatalf("Move file: %v", err)
	}
}

func TestMoveDirOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		switch {
		case r.URL.Path == "/api2/repos/r1/file/detail/":
			writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "File not found."})
		case r.URL.Path == "/api/v2.1/repos/batch-move-item/" && r.Method == http.MethodPost:
			var body struct {
				SrcRepoID string `json:"src_repo_id"`
				DstRepoID string `json:"dst_repo_id"`
				Paths     []struct {
					SrcPath string `json:"src_path"`
					DstPath string `json:"dst_path"`
				} `json:"paths"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode batch move: %v", err)
			}
			if body.SrcRepoID != "r1" || body.DstRepoID != "r1" || len(body.Paths) != 1 ||
				body.Paths[0].SrcPath != "/docs" || body.Paths[0].DstPath != "/archive" {
				t.Errorf("body = %+v", body)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"success": []map[string]string{{"src_path": "/docs"}},
				"failed":  []any{},
			})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	if err := c.Move(context.Background(), "r1", "/docs", "/archive"); err != nil {
		t.Fatalf("Move dir: %v", err)
	}
}

func TestMoveDirFailed(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api2/repos/r1/file/detail/" {
			writeJSON(w, http.StatusNotFound, map[string]string{"error_msg": "File not found."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": []any{},
			"failed":  []map[string]string{{"error_msg": "Permission denied."}},
		})
	}))
	err := c.Move(context.Background(), "r1", "/docs", "/archive")
	if err == nil || !strings.Contains(err.Error(), "Permission denied.") {
		t.Fatalf("error = %v", err)
	}
}

func TestFilesDryRun(t *testing.T) {
	c, logBuf := newDryClient(t)
	if err := c.Rename(context.Background(), "r1", "/docs/a.txt", "b.txt"); err != nil {
		t.Fatalf("dry-run Rename: %v", err)
	}
	if err := c.Mkdir(context.Background(), "r1", "/x"); err != nil {
		t.Fatalf("dry-run Mkdir: %v", err)
	}
	if err := c.RemoveFile(context.Background(), "r1", "/a.txt"); err != nil {
		t.Fatalf("dry-run RemoveFile: %v", err)
	}
	log := logBuf.String()
	for _, want := range []string{
		"[dry-run] GET http://seafile.test/api2/repos/r1/file/detail/",
		"[dry-run] POST http://seafile.test/api2/repos/r1/file/",
		"[dry-run] POST http://seafile.test/api2/repos/r1/dir/",
		"[dry-run] DELETE http://seafile.test/api2/repos/r1/file/",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("dry-run log missing %q; log=%q", want, log)
		}
	}
}
