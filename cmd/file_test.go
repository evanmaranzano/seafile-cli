package cmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestFileListRecursive(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		listDirFn: func(_ context.Context, repoID, p string, recursive bool) ([]model.Dirent, error) {
			return []model.Dirent{
				{Type: "dir", Name: "sub", ID: "d1"},
				{Type: "file", Name: "a.txt", Size: 2048, MTime: 1700000000000, ID: "f1"},
			}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "file", "list", "docs", "sub", "-r")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if len(f.listDirs) != 1 {
		t.Fatalf("ListDir calls = %d, want 1", len(f.listDirs))
	}
	got := f.listDirs[0]
	if got.RepoID != "id-docs" || got.Path != "/sub" || !got.Recursive {
		t.Errorf("ListDir = %+v, want id-docs /sub recursive", got)
	}
	for _, want := range []string{"TYPE", "NAME", "SIZE", "dir", "sub", "file", "a.txt", "2.0 KB"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestFileListDefaultPath(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "list", "docs")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if len(f.listDirs) != 1 || f.listDirs[0].Path != "/" || f.listDirs[0].Recursive {
		t.Errorf("ListDir = %+v, want root non-recursive", f.listDirs)
	}
}

func TestFileListUsage(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	if code, _, _ := bRunCreds(t, "file", "list"); code != 2 {
		t.Errorf("no args exit = %d, want 2", code)
	}
	if code, _, _ := bRunCreds(t, "file", "list", "docs", "/a", "/b"); code != 2 {
		t.Errorf("three args exit = %d, want 2", code)
	}
}

func TestFileRmDirGate(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	opts := bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "rm", "docs", "/tmp", "--dir")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "recursively delete") || !strings.Contains(errOut, "pass --yes") {
		t.Errorf("stderr = %q, want recursive delete plus --yes hint", errOut)
	}
	if len(f.removedDirs) != 0 || len(f.resolvedArgs) != 0 {
		t.Errorf("gate ran API calls: removed=%v resolved=%v", f.removedDirs, f.resolvedArgs)
	}
	if len(*opts) != 0 {
		t.Errorf("gate built an API client: %d", len(*opts))
	}
}

func TestFileRmFileGate(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	opts := bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "rm", "docs", "/tmp/a.txt")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "delete file") || !strings.Contains(errOut, "pass --yes") {
		t.Errorf("stderr = %q, want delete file plus --yes hint", errOut)
	}
	if len(f.removedFiles) != 0 || len(f.resolvedArgs) != 0 {
		t.Errorf("gate ran API calls: removed=%v resolved=%v", f.removedFiles, f.resolvedArgs)
	}
	if len(*opts) != 0 {
		t.Errorf("gate built an API client: %d", len(*opts))
	}
}

func TestFileRmFileWithYes(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "file", "rm", "docs", "/tmp/a.txt", "--yes")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if len(f.removedFiles) != 1 || f.removedFiles[0] != "id-docs|/tmp/a.txt" {
		t.Errorf("RemoveFile calls = %v, want id-docs|/tmp/a.txt", f.removedFiles)
	}
	if !strings.Contains(out, "removed file /tmp/a.txt from docs") {
		t.Errorf("output = %q, want removed line", out)
	}
}

func TestFileRmDryRunNeedsNoYes(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "rm", "docs", "/tmp/a.txt", "--dry-run")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 for dry-run without --yes; stderr = %s", code, errOut)
	}
}

func TestFileRmDirDryRunNeedsNoYes(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "rm", "docs", "/tmp", "--dir", "--dry-run")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 for --dir dry-run without --yes; stderr = %s", code, errOut)
	}
}

func TestFileRmDirWithYes(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "rm", "docs", "/tmp", "--dir", "--yes")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if len(f.removedDirs) != 1 || f.removedDirs[0] != "id-docs|/tmp" {
		t.Errorf("RemoveDir calls = %v, want id-docs|/tmp", f.removedDirs)
	}
}

func TestFileMkdirRenameMove(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)

	if code, _, errOut := bRunCreds(t, "file", "mkdir", "docs", "new"); code != 0 {
		t.Fatalf("mkdir exit = %d: %s", code, errOut)
	}
	if len(f.mkdirs) != 1 || f.mkdirs[0] != "id-docs|/new" {
		t.Errorf("Mkdir calls = %v, want id-docs|/new", f.mkdirs)
	}

	if code, _, errOut := bRunCreds(t, "file", "mv", "docs", "/a/b.txt", "b2.txt"); code != 0 {
		t.Fatalf("mv exit = %d: %s", code, errOut)
	}
	if len(f.renames) != 1 || f.renames[0] != "id-docs|/a/b.txt|b2.txt" {
		t.Errorf("Rename calls = %v, want id-docs|/a/b.txt|b2.txt", f.renames)
	}

	if code, _, errOut := bRunCreds(t, "file", "move", "docs", "/a.txt", "dst"); code != 0 {
		t.Fatalf("move exit = %d: %s", code, errOut)
	}
	if len(f.moves) != 1 || f.moves[0] != "id-docs|/a.txt|/dst" {
		t.Errorf("Move calls = %v, want id-docs|/a.txt|/dst", f.moves)
	}
}

func TestFileDownloadWritesFile(t *testing.T) {
	bEnv(t)
	dir := t.TempDir()
	f := &fakeBAPI{
		downloadFn: func(_ context.Context, repoID, p string, w io.Writer) error {
			if repoID != "id-docs" || p != "/a/b.txt" {
				t.Errorf("Download(%q, %q), want id-docs /a/b.txt", repoID, p)
			}
			_, err := w.Write([]byte("hello"))
			return err
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "file", "download", "docs", "/a/b.txt", "-o", dir)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	data, err := os.ReadFile(filepath.Join(dir, "b.txt"))
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("content = %q, want hello", data)
	}
	if !strings.Contains(out, "downloaded") || !strings.Contains(out, "b.txt") {
		t.Errorf("output = %q, want downloaded line", out)
	}
	leftover, err := filepath.Glob(filepath.Join(dir, ".seafile-cli-dl-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftover) != 0 {
		t.Errorf("temp files left behind: %v", leftover)
	}
}

func TestFileDownloadFailureKeepsTarget(t *testing.T) {
	bEnv(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "out.txt")
	f := &fakeBAPI{
		downloadFn: func(_ context.Context, _, _ string, w io.Writer) error {
			_, _ = w.Write([]byte("partial"))
			return errors.New("boom")
		},
	}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "download", "docs", "/a.txt", "-o", target)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, "boom") {
		t.Errorf("stderr = %q, want boom", errOut)
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("target exists after failed download: %v", err)
	}
	leftover, err := filepath.Glob(filepath.Join(dir, ".seafile-cli-dl-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftover) != 0 {
		t.Errorf("temp files left behind: %v", leftover)
	}
}

func TestFileDownloadOutputDir(t *testing.T) {
	bEnv(t)
	dir := t.TempDir()
	f := &fakeBAPI{
		downloadFn: func(_ context.Context, _, _ string, w io.Writer) error {
			_, err := w.Write([]byte("x"))
			return err
		},
	}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "download", "docs", "/d/report.pdf", "-o", dir)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "report.pdf")); err != nil {
		t.Errorf("expected report.pdf in %s: %v", dir, err)
	}
}

func TestFileDownloadRefusesExisting(t *testing.T) {
	bEnv(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	downloads := 0
	f := &fakeBAPI{
		downloadFn: func(_ context.Context, _, _ string, w io.Writer) error {
			downloads++
			_, err := w.Write([]byte("new"))
			return err
		},
	}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "download", "docs", "/a.txt", "-o", target)
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "--force") {
		t.Errorf("stderr = %q, want --force hint", errOut)
	}
	if downloads != 0 {
		t.Errorf("download ran %d times, want 0", downloads)
	}
	if len(f.resolvedArgs) != 0 {
		t.Errorf("refusal resolved the repo %v, want no API call before it", f.resolvedArgs)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Errorf("content = %q, want old (untouched)", data)
	}
}

func TestPublishDownloadRefusesLateTarget(t *testing.T) {
	dir := t.TempDir()
	tmpName := filepath.Join(dir, ".seafile-cli-dl-test")
	if err := os.WriteFile(tmpName, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "a.txt")
	// The target appears after the caller's pre-check but before publish.
	if err := os.WriteFile(target, []byte("late"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := publishDownload(tmpName, target, false)
	var ue *UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v, want UsageError", err)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "late" {
		t.Errorf("content = %q, want late (untouched)", data)
	}
}

func TestFileDownloadForceFailureKeepsTarget(t *testing.T) {
	bEnv(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeBAPI{
		downloadFn: func(_ context.Context, _, _ string, w io.Writer) error {
			_, _ = w.Write([]byte("partial"))
			return errors.New("boom")
		},
	}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "download", "docs", "/a.txt", "-o", target, "--force")
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr = %s", code, errOut)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Errorf("content = %q, want old (untouched after failure)", data)
	}
}

func TestFileDownloadForceOverwrites(t *testing.T) {
	bEnv(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeBAPI{
		downloadFn: func(_ context.Context, _, _ string, w io.Writer) error {
			_, err := w.Write([]byte("new"))
			return err
		},
	}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "download", "docs", "/a.txt", "-o", target, "--force")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Errorf("content = %q, want new (replaced)", data)
	}
	leftover, err := filepath.Glob(filepath.Join(dir, ".seafile-cli-dl-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(leftover) != 0 {
		t.Errorf("temp files left behind: %v", leftover)
	}
}

func TestFileUpload(t *testing.T) {
	bEnv(t)
	local := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(local, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeBAPI{
		uploadFn: func(_ context.Context, repoID, dir, localPath string, replace bool) (*model.FileMeta, error) {
			if repoID != "id-docs" || dir != "/" || localPath != local || !replace {
				t.Errorf("Upload(%q, %q, %q, %v), want id-docs / local true", repoID, dir, localPath, replace)
			}
			return &model.FileMeta{Name: "x.txt", Size: 3, Path: "/", ID: "fid"}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "file", "upload", local, "docs", "--replace")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	for _, want := range []string{"NAME", "x.txt", "3 B"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestFileUploadMissingLocal(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "file", "upload", filepath.Join(t.TempDir(), "nope.txt"), "docs")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut, "local file") {
		t.Errorf("stderr = %q, want local file error", errOut)
	}
}

func TestFileStat(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		fileMetaFn: func(_ context.Context, repoID, p string) (*model.FileMeta, error) {
			if repoID != "id-docs" || p != "/a.txt" {
				t.Errorf("FileMeta(%q, %q), want id-docs /a.txt", repoID, p)
			}
			return &model.FileMeta{Name: "a.txt", Size: 5, RepoID: repoID, Path: p, ID: "f1"}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "file", "stat", "docs", "a.txt")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	for _, want := range []string{"NAME", "a.txt", "5 B", "f1"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestFileStatUsage(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	if code, _, _ := bRunCreds(t, "file", "stat", "docs"); code != 2 {
		t.Errorf("one arg exit = %d, want 2", code)
	}
}

func TestDryRunToleratesOffline(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		resolveRepoFn: func(context.Context, string) (*model.Repo, error) {
			return nil, errors.New("offline")
		},
		listDirFn: func(context.Context, string, string, bool) ([]model.Dirent, error) {
			return nil, errors.New("offline")
		},
	}
	opts := bInstall(t, f)
	code, out, errOut := bRunCreds(t, "file", "list", "docs", "--dry-run")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %s)", code, errOut)
	}
	if out != "" {
		t.Errorf("stdout = %q, want empty in dry-run", out)
	}
	got := *opts
	if len(got) != 1 || !got[0].DryRun {
		t.Errorf("client options = %+v, want DryRun", got)
	}
}
