package cmd

import (
	"context"
	"fmt"

	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "search",
		Name:    "search",
		Usage:   "search <keyword> [--repo <repo>]",
		Summary: "Search files by name across libraries or inside one library",
		Risk:    RiskRead,
		Flags: []Flag{
			{Name: "repo", Type: FlagString, Usage: "limit the search to one library (name or ID)"},
		},
		Run: runSearch,
	})
}

// emitC renders a result, or a single "(empty)" line for an empty human table.
func emitC(c *Context, v any, headers []string, rows [][]string) error {
	if c.JQ == "" && !c.JSON && len(rows) == 0 {
		_, err := fmt.Fprintln(c.Out, "(empty)")
		return err
	}
	return cli.Emit(c.Out, c.JSON, c.JQ, v, headers, rows)
}

func runSearch(c *Context) error {
	const usage = "usage: search <keyword> [--repo <repo>]"
	if len(c.Args) != 1 || c.Args[0] == "" {
		return Usagef(usage)
	}
	ctx := context.Background()
	repoID := ""
	repoName := ""
	if name := c.Str("repo"); name != "" {
		repo, err := c.API.ResolveRepo(ctx, name)
		if err != nil {
			return err
		}
		repoID = repo.ID
		repoName = repo.Name
	}
	hits, err := c.API.Search(ctx, c.Args[0], repoID)
	if err != nil {
		return err
	}
	if hits == nil {
		hits = []model.SearchHit{}
	}
	// The per-library endpoint does not echo the library name; fill it in so
	// --json and --jq results carry repo_name too, not just the human table.
	if repoName != "" {
		for i := range hits {
			if hits[i].Repo == "" {
				hits[i].Repo = repoName
			}
		}
	}
	rows := make([][]string, 0, len(hits))
	for _, h := range hits {
		repo := h.Repo
		if repo == "" {
			repo = repoName
		}
		if repo == "" {
			repo = h.RepoID
		}
		rows = append(rows, []string{repo, h.Path, cli.Bytes(h.Size), cli.Time(h.MTime)})
	}
	return emitC(c, hits, []string{"REPO", "PATH", "SIZE", "MTIME"}, rows)
}
