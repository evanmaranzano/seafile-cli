package cmd

import (
	"context"

	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "history",
		Name:    "list",
		Usage:   "history list <repo> <path>",
		Summary: "List the revisions of a file",
		Risk:    RiskRead,
		Run:     runHistoryList,
	})
}

func runHistoryList(c *Context) error {
	const usage = "usage: history list <repo> <path>"
	if len(c.Args) != 2 || c.Args[0] == "" || c.Args[1] == "" {
		return Usagef(usage)
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	entries, err := c.API.FileHistory(ctx, repo.ID, c.Args[1])
	if err != nil {
		return err
	}
	if entries == nil {
		entries = []model.HistoryEntry{}
	}
	rows := make([][]string, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, []string{
			e.CommitID,
			cli.Time(e.MTime),
			cli.Bytes(e.Size),
			e.Creator,
			e.Desc,
		})
	}
	return emitC(c, entries, []string{"COMMIT", "MTIME", "SIZE", "CREATOR", "DESC"}, rows)
}
