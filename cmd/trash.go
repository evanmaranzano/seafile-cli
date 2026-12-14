package cmd

import (
	"context"
	"fmt"

	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "trash",
		Name:    "list",
		Usage:   "trash list <repo>",
		Summary: "List the items in a library's trash",
		Risk:    RiskRead,
		Run:     runTrashList,
	})
	Register(&Command{
		Domain:  "trash",
		Name:    "restore",
		Usage:   "trash restore <repo> <path>",
		Summary: "Restore an item from a library's trash",
		Risk:    RiskWrite,
		Run:     runTrashRestore,
	})
	Register(&Command{
		Domain:  "trash",
		Name:    "clean",
		Usage:   "trash clean <repo>",
		Summary: "Permanently empty a library's trash (requires --yes)",
		Risk:    RiskHighWrite,
		Run:     runTrashClean,
	})
}

type trashRestoreResult struct {
	RepoID   string `json:"repo_id"`
	Path     string `json:"path"`
	Restored bool   `json:"restored"`
}

type trashCleanResult struct {
	RepoID  string `json:"repo_id"`
	Cleaned bool   `json:"cleaned"`
}

func runTrashList(c *Context) error {
	const usage = "usage: trash list <repo>"
	if len(c.Args) != 1 || c.Args[0] == "" {
		return Usagef(usage)
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	entries, err := c.API.TrashList(ctx, repo.ID)
	if err != nil {
		return err
	}
	if entries == nil {
		entries = []model.TrashEntry{}
	}
	rows := make([][]string, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, []string{
			e.Name,
			e.Path,
			cli.Bytes(e.Size),
			cli.Time(e.MTime),
			e.DeletedBy,
		})
	}
	return emitC(c, entries, []string{"NAME", "PATH", "SIZE", "MTIME", "DELETED_BY"}, rows)
}

func runTrashRestore(c *Context) error {
	const usage = "usage: trash restore <repo> <path>"
	if len(c.Args) != 2 || c.Args[0] == "" || c.Args[1] == "" {
		return Usagef(usage)
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	if err := c.API.TrashRestore(ctx, repo.ID, c.Args[1]); err != nil {
		return err
	}
	result := trashRestoreResult{RepoID: repo.ID, Path: c.Args[1], Restored: true}
	return emitC(c, result, nil, [][]string{{"restored " + c.Args[1]}})
}

func runTrashClean(c *Context) error {
	const usage = "usage: trash clean <repo>"
	if len(c.Args) != 1 || c.Args[0] == "" {
		return Usagef(usage)
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	if err := c.API.TrashClean(ctx, repo.ID); err != nil {
		return err
	}
	result := trashCleanResult{RepoID: repo.ID, Cleaned: true}
	return emitC(c, result, nil, [][]string{{fmt.Sprintf("emptied trash of %s", repo.Name)}})
}
