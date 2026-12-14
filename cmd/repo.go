package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "repo",
		Name:    "list",
		Usage:   "repo list [--type mine|shared|group]",
		Summary: "List libraries (repos) available to you",
		Risk:    RiskRead,
		Flags: []Flag{
			{Name: "type", Type: FlagString, Usage: "mine, shared or group"},
		},
		Run: runRepoList,
	})
	Register(&Command{
		Domain:  "repo",
		Name:    "info",
		Usage:   "repo info <repo>",
		Summary: "Show one library",
		Risk:    RiskRead,
		Run:     runRepoInfo,
	})
	Register(&Command{
		Domain:  "repo",
		Name:    "create",
		Usage:   "repo create <name> [--desc TEXT]",
		Summary: "Create a library",
		Risk:    RiskWrite,
		Flags: []Flag{
			{Name: "desc", Type: FlagString, Usage: "library description"},
		},
		Run: runRepoCreate,
	})
	Register(&Command{
		Domain:  "repo",
		Name:    "rename",
		Usage:   "repo rename <repo> <new-name>",
		Summary: "Rename a library",
		Risk:    RiskWrite,
		Run:     runRepoRename,
	})
	Register(&Command{
		Domain:  "repo",
		Name:    "remove",
		Usage:   "repo remove <repo>",
		Summary: "Delete a library and all of its files",
		Risk:    RiskHighWrite,
		Run:     runRepoRemove,
	})
}

func runRepoList(c *Context) error {
	if len(c.Args) != 0 {
		return Usagef("usage: seafile-cli repo list [--type mine|shared|group]")
	}
	typ := c.Str("type")
	switch typ {
	case "", "mine", "shared", "group":
	default:
		return Usagef("invalid --type %q: use mine, shared or group", typ)
	}
	repos, err := c.API.ListRepos(context.Background(), typ)
	if c.DryRun && err != nil {
		// The request was already printed; keep dry-run at exit 0.
		return nil
	}
	if err != nil {
		return err
	}
	if repos == nil {
		repos = []model.Repo{}
	}
	rows := make([][]string, 0, len(repos))
	for _, r := range repos {
		rows = append(rows, []string{r.Name, r.ID, cli.Bytes(r.Size), cli.Time(r.Modified), r.Type})
	}
	if len(rows) == 0 && c.JQ == "" && !c.JSON {
		_, err := fmt.Fprintln(c.Out, "(empty)")
		return err
	}
	return cli.Emit(c.Out, c.JSON, c.JQ, repos, []string{"NAME", "ID", "SIZE", "MODIFIED", "TYPE"}, rows)
}

func runRepoInfo(c *Context) error {
	if len(c.Args) != 1 || c.Args[0] == "" {
		return Usagef("usage: seafile-cli repo info <repo>")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	if c.DryRun {
		return nil
	}
	encrypted := "no"
	if repo.Encrypted {
		encrypted = "yes"
	}
	rows := [][]string{{
		repo.Name,
		repo.ID,
		cli.Bytes(repo.Size),
		cli.Time(repo.Modified),
		repo.Type,
		repo.Owner,
		repo.Permission,
		encrypted,
	}}
	headers := []string{"NAME", "ID", "SIZE", "MODIFIED", "TYPE", "OWNER", "PERMISSION", "ENCRYPTED"}
	return cli.Emit(c.Out, c.JSON, c.JQ, repo, headers, rows)
}

func runRepoCreate(c *Context) error {
	if len(c.Args) != 1 || strings.TrimSpace(c.Args[0]) == "" {
		return Usagef("usage: seafile-cli repo create <name> [--desc TEXT]")
	}
	name := c.Args[0]
	repo, err := c.API.CreateRepo(context.Background(), name, c.Str("desc"))
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if repo == nil {
		return fmt.Errorf("create repo %q: empty response", name)
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, repo, nil, nil)
	}
	fmt.Fprintf(c.Out, "created repo %s (%s)\n", repo.Name, repo.ID)
	return nil
}

func runRepoRename(c *Context) error {
	if len(c.Args) != 2 || c.Args[0] == "" || c.Args[1] == "" {
		return Usagef("usage: seafile-cli repo rename <repo> <new-name>")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	newName := c.Args[1]
	err = c.API.RenameRepo(context.Background(), repo.ID, newName)
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"id":       repo.ID,
			"old_name": repo.Name,
			"name":     newName,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "renamed repo %s to %s\n", repo.Name, newName)
	return nil
}

func runRepoRemove(c *Context) error {
	if len(c.Args) != 1 || c.Args[0] == "" {
		return Usagef("usage: seafile-cli repo remove <repo>")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	err = c.API.DeleteRepo(context.Background(), repo.ID)
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"id":      repo.ID,
			"name":    repo.Name,
			"removed": true,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "removed repo %s (%s)\n", repo.Name, repo.ID)
	return nil
}
