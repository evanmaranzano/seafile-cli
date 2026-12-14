package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestTrashList(t *testing.T) {
	f := &fakeC{
		trashListFn: func(_ context.Context, repoID string) ([]model.TrashEntry, error) {
			if repoID != "id-docs" {
				t.Errorf("repoID = %q, want id-docs", repoID)
			}
			return []model.TrashEntry{{
				RepoID: "id-docs", Name: "old.txt", Path: "/old.txt",
				MTime: 1700000000000, Size: 512, DeletedBy: "bob",
			}}, nil
		},
	}
	out, err := cTestRun(t, "trash", "list", f, nil, "docs")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"NAME", "PATH", "DELETED_BY", "old.txt", "512 B", "bob"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestTrashListEmpty(t *testing.T) {
	out, err := cTestRun(t, "trash", "list", &fakeC{}, nil, "docs")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if out != "(empty)\n" {
		t.Errorf("output = %q, want (empty)", out)
	}
}

func TestTrashRestore(t *testing.T) {
	f := &fakeC{}
	out, err := cTestRun(t, "trash", "restore", f, nil, "docs", "/old.txt")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(f.restored) != 1 || f.restored[0] != "id-docs|/old.txt" {
		t.Errorf("TrashRestore calls = %v, want [id-docs|/old.txt]", f.restored)
	}
	if !strings.Contains(out, "restored /old.txt") {
		t.Errorf("output = %q, want restore line", out)
	}
}

func TestTrashClean(t *testing.T) {
	f := &fakeC{}
	out, err := cTestRun(t, "trash", "clean", f, nil, "docs")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(f.cleaned) != 1 || f.cleaned[0] != "id-docs" {
		t.Errorf("TrashClean calls = %v, want [id-docs]", f.cleaned)
	}
	if !strings.Contains(out, "emptied trash of docs") {
		t.Errorf("output = %q, want clean line", out)
	}
}

func TestTrashUsage(t *testing.T) {
	_, err := cTestRun(t, "trash", "restore", &fakeC{}, nil, "docs")
	cRequireUsage(t, err)
	_, err = cTestRun(t, "trash", "clean", &fakeC{}, nil)
	cRequireUsage(t, err)
}
