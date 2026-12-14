package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testToken = "test-token"

func newTestClient(t *testing.T, h http.Handler) (*Client, *bytes.Buffer) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	logBuf := &bytes.Buffer{}
	c, ok := New(Options{Server: srv.URL + "///", Token: testToken, Log: logBuf}).(*Client)
	if !ok {
		t.Fatal("New did not return *Client")
	}
	return c, logBuf
}

func newDryClient(t *testing.T) (*Client, *bytes.Buffer) {
	t.Helper()
	logBuf := &bytes.Buffer{}
	c, ok := New(Options{Server: "http://seafile.test", Token: testToken, DryRun: true, Log: logBuf}).(*Client)
	if !ok {
		t.Fatal("New did not return *Client")
	}
	return c, logBuf
}

func authOK(t *testing.T, r *http.Request) {
	t.Helper()
	if got, want := r.Header.Get("Authorization"), "Token "+testToken; got != want {
		t.Errorf("%s %s: Authorization = %q, want %q", r.Method, r.URL.Path, got, want)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func wantError(t *testing.T, err error, status int, msg string) *Error {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with status %d, got nil", status)
	}
	var ae *Error
	if !errors.As(err, &ae) {
		t.Fatalf("error %v (%T) is not *api.Error", err, err)
	}
	if ae.Status != status {
		t.Errorf("Status = %d, want %d", ae.Status, status)
	}
	if msg != "" && !strings.Contains(ae.Msg, msg) {
		t.Errorf("Msg = %q, want substring %q", ae.Msg, msg)
	}
	if ae.Method == "" || ae.URL == "" {
		t.Errorf("Error should carry Method and URL, got %+v", ae)
	}
	return ae
}

func TestErrorMessageRedactsToken(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error_msg": "invalid token " + testToken,
		})
	}))
	_, err := c.ListRepos(context.Background(), "mine")
	ae := wantError(t, err, http.StatusUnauthorized, "invalid token")
	if strings.Contains(ae.Msg, testToken) {
		t.Errorf("Msg leaks the token: %q", ae.Msg)
	}
	if !strings.Contains(ae.Msg, "***") {
		t.Errorf("Msg = %q, want the token replaced by ***", ae.Msg)
	}
}

func TestPingOK(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authOK(t, r)
		if r.Method != http.MethodGet || r.URL.Path != "/api2/auth/ping/" {
			t.Errorf("got %s %s, want GET /api2/auth/ping/", r.Method, r.URL.Path)
		}
		writeJSON(w, http.StatusOK, "pong")
	}))
	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestPingErrorMapped(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error_msg": "boom"})
	}))
	err := c.Ping(context.Background())
	ae := wantError(t, err, http.StatusInternalServerError, "boom")
	if !strings.HasSuffix(ae.URL, "/api2/auth/ping/") {
		t.Errorf("URL = %q, want suffix /api2/auth/ping/", ae.URL)
	}
}

func TestPingPlainTextError(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway\n"))
	}))
	wantError(t, c.Ping(context.Background()), http.StatusBadGateway, "bad gateway")
}

func TestDryRunPing(t *testing.T) {
	c, logBuf := newDryClient(t)
	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("dry-run Ping: %v", err)
	}
	got := logBuf.String()
	if !strings.Contains(got, "[dry-run] GET http://seafile.test/api2/auth/ping/") {
		t.Errorf("dry-run log = %q", got)
	}
}

func TestDryRunSendsNothing(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
	}))
	t.Cleanup(srv.Close)
	logBuf := &bytes.Buffer{}
	c := New(Options{Server: srv.URL + "/", Token: testToken, DryRun: true, Log: logBuf}).(*Client)
	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("dry-run Ping: %v", err)
	}
	repos, err := c.ListRepos(context.Background(), "mine")
	if err != nil {
		t.Fatalf("dry-run ListRepos: %v", err)
	}
	if len(repos) != 0 {
		t.Errorf("dry-run repos = %v", repos)
	}
	if hits != 0 {
		t.Errorf("dry-run sent %d requests to the server", hits)
	}
	if log := logBuf.String(); !strings.Contains(log, "[dry-run] GET "+srv.URL+"/api2/repos/") {
		t.Errorf("dry-run log = %q", log)
	}
}

func TestContextCanceled(t *testing.T) {
	c, _ := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := c.Ping(ctx)
	if err == nil {
		t.Fatal("expected an error from a canceled context")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestSanitizeURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://h/seafhttp/upload-api/abc123", "http://h/seafhttp/upload-api/***"},
		{"http://h/seafhttp/files/tok/name.txt?dl=1", "http://h/seafhttp/files/***/name.txt?dl=1"},
		{"http://h/api/v2.1/share-links/deadbeef/", "http://h/api/v2.1/share-links/***/"},
		{"http://h/api/v2.1/share-links/", "http://h/api/v2.1/share-links/"},
		{"http://h/api2/repos/r1/?p=%2Fx", "http://h/api2/repos/r1/?p=%2Fx"},
	}
	for _, tc := range cases {
		if got := sanitizeURL(tc.in); got != tc.want {
			t.Errorf("sanitizeURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDryRunRedactsShareToken(t *testing.T) {
	c, logBuf := newDryClient(t)
	if err := c.DeleteShareLink(context.Background(), "deadbeef"); err != nil {
		t.Fatalf("dry-run DeleteShareLink: %v", err)
	}
	log := logBuf.String()
	if !strings.Contains(log, "/api/v2.1/share-links/***/") {
		t.Errorf("dry-run log = %q, want a redacted share token", log)
	}
	if strings.Contains(log, "deadbeef") {
		t.Errorf("dry-run log leaks the share token: %q", log)
	}
}

func TestVerboseLogging(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, "pong")
	}))
	t.Cleanup(srv.Close)
	logBuf := &bytes.Buffer{}
	c := New(Options{Server: srv.URL, Token: testToken, Verbose: true, Log: logBuf}).(*Client)
	if err := c.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if got := logBuf.String(); !strings.Contains(got, "[http] GET ") || !strings.Contains(got, "-> 200") {
		t.Errorf("verbose log = %q, want a line like [http] GET URL -> 200", got)
	}
}

func TestVerboseRedactsFileServerToken(t *testing.T) {
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api2/repos/r1/file/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, srvURL+"/seafhttp/files/supersecret/a.txt")
	})
	mux.HandleFunc("/seafhttp/files/supersecret/a.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("data"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	srvURL = srv.URL
	logBuf := &bytes.Buffer{}
	c := New(Options{Server: srv.URL, Token: testToken, Verbose: true, Log: logBuf}).(*Client)
	if err := c.Download(context.Background(), "r1", "/a.txt", io.Discard); err != nil {
		t.Fatalf("Download: %v", err)
	}
	log := logBuf.String()
	if !strings.Contains(log, "/seafhttp/files/***/a.txt") {
		t.Errorf("verbose log = %q, want redacted file-server token", log)
	}
	if strings.Contains(log, "supersecret") || strings.Contains(log, testToken) {
		t.Errorf("verbose log leaks a token: %q", log)
	}
}
