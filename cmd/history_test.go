package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestHistoryList(t *testing.T) {
	f := &fakeC{
		historyFn: func(_ context.Context, repoID, path string) ([]model.HistoryEntry, error) {
			if repoID != "id-docs" || path != "/a.txt" {
				t.Errorf("FileHistory(%q, %q), want (id-docs, /a.txt)", repoID, path)
			}
			return []model.HistoryEntry{{
				CommitID: "c0ffee", MTime: 1700000000000, Size: 2048,
				Creator: "alice", Desc: "update report",
			}}, nil
		},
	}
	out, err := cTestRun(t, "history", "list", f, nil, "docs", "/a.txt")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"COMMIT", "MTIME", "SIZE", "CREATOR", "c0ffee", "2.0 KB", "alice", "update report"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestHistoryListEmpty(t *testing.T) {
	out, err := cTestRun(t, "history", "list", &fakeC{}, nil, "docs", "/none.txt")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if out != "(empty)\n" {
		t.Errorf("output = %q, want (empty)", out)
	}
}

func TestHistoryUsage(t *testing.T) {
	_, err := cTestRun(t, "history", "list", &fakeC{}, nil, "docs")
	cRequireUsage(t, err)
}
