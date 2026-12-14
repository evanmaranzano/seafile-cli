package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestStarAdd(t *testing.T) {
	f := &fakeC{}
	out, err := cTestRun(t, "star", "add", f, nil, "docs", "/a.txt")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(f.starCalls) != 1 || f.starCalls[0] != "id-docs|/a.txt" {
		t.Errorf("Star calls = %v, want [id-docs|/a.txt]", f.starCalls)
	}
	if !strings.Contains(out, "starred docs:/a.txt") {
		t.Errorf("output = %q, want starred line", out)
	}
}

func TestStarAddUsage(t *testing.T) {
	_, err := cTestRun(t, "star", "add", &fakeC{}, nil, "docs")
	cRequireUsage(t, err)
}

func TestStarRemove(t *testing.T) {
	f := &fakeC{}
	out, err := cTestRun(t, "star", "rm", f, nil, "docs", "/a.txt")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(f.unstarCalls) != 1 || f.unstarCalls[0] != "id-docs|/a.txt" {
		t.Errorf("Unstar calls = %v, want [id-docs|/a.txt]", f.unstarCalls)
	}
	if !strings.Contains(out, "unstarred docs:/a.txt") {
		t.Errorf("output = %q, want unstarred line", out)
	}
}

func TestStarList(t *testing.T) {
	f := &fakeC{
		listStarFn: func(context.Context) ([]model.StarredItem, error) {
			return []model.StarredItem{
				{RepoID: "r1", Repo: "docs", Path: "/a.txt", MTime: 1700000000000},
				{RepoID: "r1", Repo: "docs", Path: "/folder", IsDir: true},
			}, nil
		},
	}
	out, err := cTestRun(t, "star", "list", f, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"REPO", "docs", "/a.txt", "file", "dir", "/folder"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestStarListEmpty(t *testing.T) {
	out, err := cTestRun(t, "star", "list", &fakeC{}, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if out != "(empty)\n" {
		t.Errorf("output = %q, want (empty)", out)
	}
}
