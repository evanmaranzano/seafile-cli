package cmd

import (
	"context"
	"fmt"

	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "star",
		Name:    "add",
		Usage:   "star add <repo> <path>",
		Summary: "Star a file or folder",
		Risk:    RiskWrite,
		Run:     runStarAdd,
	})
	Register(&Command{
		Domain:  "star",
		Name:    "rm",
		Usage:   "star rm <repo> <path>",
		Summary: "Remove a file or folder from starred items",
		Risk:    RiskWrite,
		Run:     runStarRemove,
	})
	Register(&Command{
		Domain:  "star",
		Name:    "list",
		Usage:   "star list",
		Summary: "List starred files and folders",
		Risk:    RiskRead,
		Run:     runStarList,
	})
}

type starResult struct {
	RepoID  string `json:"repo_id"`
	Path    string `json:"path"`
	Starred bool   `json:"starred"`
}

func runStarAdd(c *Context) error {
	const usage = "usage: star add <repo> <path>"
	if len(c.Args) != 2 || c.Args[0] == "" || c.Args[1] == "" {
		return Usagef(usage)
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	if err := c.API.Star(ctx, repo.ID, c.Args[1]); err != nil {
		return err
	}
	result := starResult{RepoID: repo.ID, Path: c.Args[1], Starred: true}
	return emitC(c, result, nil, [][]string{{fmt.Sprintf("starred %s:%s", repo.Name, c.Args[1])}})
}

func runStarRemove(c *Context) error {
	const usage = "usage: star rm <repo> <path>"
	if len(c.Args) != 2 || c.Args[0] == "" || c.Args[1] == "" {
		return Usagef(usage)
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	if err := c.API.Unstar(ctx, repo.ID, c.Args[1]); err != nil {
		return err
	}
	result := starResult{RepoID: repo.ID, Path: c.Args[1], Starred: false}
	return emitC(c, result, nil, [][]string{{fmt.Sprintf("unstarred %s:%s", repo.Name, c.Args[1])}})
}

func runStarList(c *Context) error {
	if len(c.Args) != 0 {
		return Usagef("usage: star list")
	}
	items, err := c.API.ListStarred(context.Background())
	if err != nil {
		return err
	}
	if items == nil {
		items = []model.StarredItem{}
	}
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		repo := it.Repo
		if repo == "" {
			repo = it.RepoID
		}
		kind := "file"
		if it.IsDir {
			kind = "dir"
		}
		rows = append(rows, []string{repo, it.Path, kind, cli.Time(it.MTime)})
	}
	return emitC(c, items, []string{"REPO", "PATH", "TYPE", "MTIME"}, rows)
}
