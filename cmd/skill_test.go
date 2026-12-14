package cmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionFlagAndCommand(t *testing.T) {
	bEnv(t)
	previousVersion, previousCommit := Version, Commit
	Version, Commit = "1.2.3", "abc123"
	t.Cleanup(func() { Version, Commit = previousVersion, previousCommit })

	want := "seafile-cli 1.2.3 (abc123)\n"
	for _, args := range [][]string{{"--version"}, {"version"}} {
		code, out, errOut := bRun(t, args...)
		if code != 0 {
			t.Fatalf("%v: exit = %d, want 0 (stderr %q)", args, code, errOut)
		}
		if out != want {
			t.Errorf("%v: stdout = %q, want %q", args, out, want)
		}
	}
}

func setSkillDoc(t *testing.T, doc string) {
	t.Helper()
	previous := SkillDoc
	SkillDoc = doc
	t.Cleanup(func() { SkillDoc = previous })
}

func skillPath(t *testing.T, dir string) string {
	t.Helper()
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("abs %q: %v", dir, err)
	}
	return filepath.Join(abs, "seafile-cli", "SKILL.md")
}

func TestSkillInstallWritesFile(t *testing.T) {
	bEnv(t)
	doc := "---\nname: seafile-cli\n---\n\n# skill body\n"
	setSkillDoc(t, doc)
	dir := t.TempDir()

	code, out, errOut := bRun(t, "skill", "install", "--dir", dir)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, errOut)
	}
	path := skillPath(t, dir)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read installed skill: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("installed SKILL.md is empty")
	}
	if string(data) != doc {
		t.Errorf("installed content = %q, want %q", data, doc)
	}
	if got := strings.TrimSpace(out); got != path {
		t.Errorf("stdout = %q, want absolute path %q", got, path)
	}
}

func TestSkillInstallRefusesExistingWithoutForce(t *testing.T) {
	bEnv(t)
	setSkillDoc(t, "new\n")
	dir := t.TempDir()
	path := skillPath(t, dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	code, _, errOut := bRun(t, "skill", "install", "--dir", dir)
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "already exists") {
		t.Errorf("stderr = %q, want already exists", errOut)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != "old\n" {
		t.Errorf("content = %q, want untouched", data)
	}
}

func TestSkillInstallForceOverwrites(t *testing.T) {
	bEnv(t)
	doc := "replacement\n"
	setSkillDoc(t, doc)
	dir := t.TempDir()
	path := skillPath(t, dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	code, _, errOut := bRun(t, "skill", "install", "--dir", dir, "--force")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, errOut)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != doc {
		t.Errorf("content = %q, want %q", data, doc)
	}
}

func TestSkillInstallPrintDoesNotWrite(t *testing.T) {
	bEnv(t)
	doc := "printed skill\n"
	setSkillDoc(t, doc)
	dir := t.TempDir()

	code, out, errOut := bRun(t, "skill", "install", "--dir", dir, "--print")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, errOut)
	}
	if out != doc {
		t.Errorf("stdout = %q, want %q", out, doc)
	}
	if _, err := os.Stat(skillPath(t, dir)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat = %v, want file not to exist", err)
	}
}

func TestSkillInstallDryRunDoesNotWrite(t *testing.T) {
	bEnv(t)
	setSkillDoc(t, "dry run\n")
	dir := t.TempDir()

	code, out, errOut := bRun(t, "skill", "install", "--dir", dir, "--dry-run")
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (stderr %q)", code, errOut)
	}
	path := skillPath(t, dir)
	if !strings.Contains(out, path) {
		t.Errorf("stdout = %q, want path %q", out, path)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat = %v, want file not to exist", err)
	}
}
