package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestRepoListHuman(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		listReposFn: func(_ context.Context, typ string) ([]model.Repo, error) {
			if typ != "" {
				t.Errorf("ListRepos type = %q, want empty", typ)
			}
			return []model.Repo{{
				Name: "docs", ID: "id1", Size: 2048, Modified: 1700000000000, Type: "mine",
			}}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "list")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	for _, want := range []string{"NAME", "ID", "SIZE", "MODIFIED", "TYPE", "docs", "id1", "2.0 KB", "mine"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRepoListTypeFlag(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "repo", "list", "--type", "shared")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if len(f.listTypes) != 1 || f.listTypes[0] != "shared" {
		t.Errorf("ListRepos types = %v, want [shared]", f.listTypes)
	}
}

func TestRepoListInvalidType(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "repo", "list", "--type", "everything")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, "invalid --type") {
		t.Errorf("stderr = %q, want invalid --type", errOut)
	}
	if len(f.listTypes) != 0 {
		t.Errorf("ListRepos called %d times before validation", len(f.listTypes))
	}
}

func TestRepoListJSON(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		listReposFn: func(context.Context, string) ([]model.Repo, error) {
			return []model.Repo{
				{Name: "docs", ID: "id1", Type: "mine"},
				{Name: "notes", ID: "id2", Type: "shared"},
			}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "list", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	var repos []model.Repo
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &repos); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if len(repos) != 2 || repos[0].Name != "docs" || repos[1].ID != "id2" {
		t.Errorf("repos = %+v, want docs and id2", repos)
	}
}

func TestRepoListJQ(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		listReposFn: func(context.Context, string) ([]model.Repo, error) {
			return []model.Repo{{Name: "docs"}, {Name: "notes"}}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "list", "--jq", ".[].name")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if strings.TrimSpace(out) != "docs\nnotes" {
		t.Errorf("jq output = %q, want docs and notes", out)
	}
}

func TestRepoInfo(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		resolveRepoFn: func(_ context.Context, nameOrID string) (*model.Repo, error) {
			if nameOrID != "docs" {
				t.Errorf("resolved %q, want docs", nameOrID)
			}
			return &model.Repo{
				Name: "docs", ID: "id1", Size: 4096, Modified: 1700000000000,
				Type: "mine", Owner: "alice", Permission: "rw", Encrypted: true,
			}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "info", "docs")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	for _, want := range []string{"NAME", "OWNER", "alice", "rw", "yes", "4.0 KB"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRepoInfoUsage(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	if code, _, _ := bRunCreds(t, "repo", "info"); code != 2 {
		t.Errorf("no args exit = %d, want 2", code)
	}
	if code, _, _ := bRunCreds(t, "repo", "info", "a", "b"); code != 2 {
		t.Errorf("two args exit = %d, want 2", code)
	}
}

func TestRepoCreate(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{
		createRepoFn: func(_ context.Context, name, desc string) (*model.Repo, error) {
			if name != "newrepo" || desc != "hello" {
				t.Errorf("CreateRepo(%q, %q), want newrepo/hello", name, desc)
			}
			return &model.Repo{Name: name, ID: "id-newrepo"}, nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "create", "newrepo", "--desc", "hello")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "created repo newrepo (id-newrepo)") {
		t.Errorf("output = %q, want created line", out)
	}
}

func TestRepoRename(t *testing.T) {
	bEnv(t)
	var gotID, gotName string
	f := &fakeBAPI{
		renameRepoFn: func(_ context.Context, repoID, newName string) error {
			gotID, gotName = repoID, newName
			return nil
		},
	}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "rename", "docs", "docs2")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if gotID != "id-docs" || gotName != "docs2" {
		t.Errorf("RenameRepo(%q, %q), want id-docs/docs2", gotID, gotName)
	}
	if !strings.Contains(out, "renamed repo docs to docs2") {
		t.Errorf("output = %q, want renamed line", out)
	}
}

func TestRepoRemoveGate(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, _, errOut := bRunCreds(t, "repo", "remove", "docs")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut, `would remove repo "docs"`) || !strings.Contains(errOut, "pass --yes") {
		t.Errorf("stderr = %q, want what-would-happen plus --yes hint", errOut)
	}
	if len(f.deletedRepos) != 0 || len(f.resolvedArgs) != 0 {
		t.Errorf("gate ran API calls: deleted=%v resolved=%v", f.deletedRepos, f.resolvedArgs)
	}
}

func TestRepoRemoveYes(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "remove", "docs", "--yes")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if len(f.deletedRepos) != 1 || f.deletedRepos[0] != "id-docs" {
		t.Errorf("DeleteRepo calls = %v, want [id-docs]", f.deletedRepos)
	}
	if !strings.Contains(out, "removed repo docs (id-docs)") {
		t.Errorf("output = %q, want removed line", out)
	}
}

func TestRepoRemoveJSON(t *testing.T) {
	bEnv(t)
	f := &fakeBAPI{}
	bInstall(t, f)
	code, out, errOut := bRunCreds(t, "repo", "remove", "docs", "--yes", "--json")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if got["id"] != "id-docs" || got["removed"] != true {
		t.Errorf("JSON = %v, want id-docs and removed", got)
	}
}
