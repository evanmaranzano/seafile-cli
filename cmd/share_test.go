package cmd

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/api"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestShareCreateDefaults(t *testing.T) {
	f := &fakeC{}
	out, err := cTestRun(t, "share", "create", f, nil, "docs", "/q3/report.pdf")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(f.shareOpts) != 1 {
		t.Fatalf("CreateShareLink calls = %d, want 1", len(f.shareOpts))
	}
	got := f.shareOpts[0]
	if got.ExpireDays != 0 || got.Password != "" {
		t.Errorf("opts = %+v, want zero expiry and no code", got)
	}
	if !got.Permissions["can_download"] || got.Permissions["can_edit"] || got.Permissions["can_upload"] {
		t.Errorf("permissions = %v, want download only", got.Permissions)
	}
	for _, want := range []string{"http://example/f/tok/", "never", "TOKEN", "LINK"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestShareCreateFlags(t *testing.T) {
	f := &fakeC{
		createShareFn: func(_ context.Context, _, _ string, opts api.ShareOpts) (*model.ShareLink, error) {
			return &model.ShareLink{
				Token: "tok7", Link: "http://example/f/tok7/",
				ExpireDays: opts.ExpireDays, HasPassword: opts.Password != "",
			}, nil
		},
	}
	flags := map[string]string{"expire-days": "7", "share-code": "code1", "no-download": "true"}
	out, err := cTestRun(t, "share", "create", f, flags, "docs", "/a.txt")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	got := f.shareOpts[0]
	if got.ExpireDays != 7 || got.Password != "code1" {
		t.Errorf("opts = %+v, want expiry 7 and code code1", got)
	}
	if got.Permissions["can_download"] {
		t.Errorf("permissions = %v, want can_download false", got.Permissions)
	}
	for _, want := range []string{"http://example/f/tok7/", "7 days", "yes"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestShareCreateUpload(t *testing.T) {
	f := &fakeC{}
	if _, err := cTestRun(t, "share", "create", f, map[string]string{"upload": "true"}, "docs", "/drop"); err != nil {
		t.Fatalf("run: %v", err)
	}
	got := f.shareOpts[0]
	if !got.Permissions["can_upload"] || !got.Permissions["can_download"] {
		t.Errorf("permissions = %v, want upload and download", got.Permissions)
	}
}

func TestShareCreateRejectsBothPermissions(t *testing.T) {
	f := &fakeC{}
	flags := map[string]string{"no-download": "true", "upload": "true"}
	_, err := cTestRun(t, "share", "create", f, flags, "docs", "/a.txt")
	cRequireUsage(t, err)
	if len(f.shareOpts) != 0 {
		t.Errorf("CreateShareLink called despite usage error")
	}
}

func TestShareCreateRejectsBadExpiry(t *testing.T) {
	_, err := cTestRun(t, "share", "create", &fakeC{}, map[string]string{"expire-days": "-1"}, "docs", "/a.txt")
	cRequireUsage(t, err)
}

func TestShareCreateUsage(t *testing.T) {
	_, err := cTestRun(t, "share", "create", &fakeC{}, nil, "docs")
	cRequireUsage(t, err)
}

func TestShareList(t *testing.T) {
	f := &fakeC{
		listShareFn: func(_ context.Context, repoID, path string) ([]model.ShareLink, error) {
			if repoID != "id-docs" {
				t.Errorf("repoID = %q, want id-docs", repoID)
			}
			if path != "/dir" {
				t.Errorf("path = %q, want /dir", path)
			}
			return []model.ShareLink{{
				Token: "tok1", Name: "a.txt", Type: "file", Path: "/dir/a.txt",
				ExpireDays: 3, HasPassword: true, ViewCnt: 2, DownloadCnt: 1,
			}}, nil
		},
	}
	out, err := cTestRun(t, "share", "list", f, nil, "docs", "/dir")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"tok1", "a.txt", "3 days", "yes", "VIEWS", "DOWNLOADS"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestShareListEmpty(t *testing.T) {
	f := &fakeC{
		listShareFn: func(_ context.Context, repoID, path string) ([]model.ShareLink, error) {
			if repoID != "id-docs" || path != "" {
				t.Errorf("ListShareLinks(%q, %q), want (id-docs, \"\")", repoID, path)
			}
			return nil, nil
		},
	}
	out, err := cTestRun(t, "share", "list", f, nil, "docs")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if out != "(empty)\n" {
		t.Errorf("output = %q, want (empty)", out)
	}
}

func TestShareRemove(t *testing.T) {
	f := &fakeC{}
	out, err := cTestRun(t, "share", "rm", f, nil, "tok1")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(f.deletedShares) != 1 || f.deletedShares[0] != "tok1" {
		t.Errorf("DeleteShareLink calls = %v, want [tok1]", f.deletedShares)
	}
	if !strings.Contains(out, "removed share link tok1") {
		t.Errorf("output = %q, want removal line", out)
	}
}

func TestShareOpen(t *testing.T) {
	f := &fakeC{
		getShareFn: func(_ context.Context, token string) (*model.ShareLink, error) {
			if token != "tok2" {
				t.Errorf("GetShareLink(%q), want tok2", token)
			}
			return &model.ShareLink{
				Token: "tok2", Link: "http://example/f/tok2/", HasPassword: true,
			}, nil
		},
	}
	out, err := cTestRun(t, "share", "open", f, nil, "tok2")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"http://example/f/tok2/", "ENCRYPTED", "yes"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestShareOpenNotFound(t *testing.T) {
	f := &fakeC{
		getShareFn: func(context.Context, string) (*model.ShareLink, error) {
			return nil, &api.Error{Status: http.StatusNotFound, Method: "GET",
				URL: "/api/v2.1/share-links/missing/", Msg: "Share link not found."}
		},
	}
	_, err := cTestRun(t, "share", "open", f, nil, "missing")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestShareOpenNilLink(t *testing.T) {
	f := &fakeC{
		getShareFn: func(context.Context, string) (*model.ShareLink, error) {
			return nil, nil
		},
	}
	_, err := cTestRun(t, "share", "open", f, nil, "missing")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestShareOpenUsage(t *testing.T) {
	_, err := cTestRun(t, "share", "open", &fakeC{}, nil)
	cRequireUsage(t, err)
}
