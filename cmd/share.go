package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/evanmaranzano/seafile-cli/internal/api"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "share",
		Name:    "create",
		Usage:   "share create <repo> <path> [--expire-days N] [--share-code CODE] [--no-download|--upload]",
		Summary: "Create a share link for a file or folder",
		Risk:    RiskWrite,
		Flags: []Flag{
			{Name: "expire-days", Type: FlagInt, Default: "0", Usage: "link expiry in days (0 = never)"},
			{Name: "share-code", Type: FlagString, Usage: "secret code protecting the link"},
			{Name: "no-download", Type: FlagBool, Usage: "forbid downloading"},
			{Name: "upload", Type: FlagBool, Usage: "allow uploading to a shared folder"},
		},
		Run: runShareCreate,
	})
	Register(&Command{
		Domain:  "share",
		Name:    "list",
		Usage:   "share list <repo> [path]",
		Summary: "List share links in a library, optionally under one path",
		Risk:    RiskRead,
		Run:     runShareList,
	})
	Register(&Command{
		Domain:  "share",
		Name:    "rm",
		Usage:   "share rm <token>",
		Summary: "Delete a share link",
		Risk:    RiskWrite,
		Run:     runShareRemove,
	})
	Register(&Command{
		Domain:  "share",
		Name:    "open",
		Usage:   "share open <token>",
		Summary: "Show a share link and whether it is secret-code protected",
		Risk:    RiskRead,
		Run:     runShareOpen,
	})
}

type shareRemoveResult struct {
	Token   string `json:"token"`
	Deleted bool   `json:"deleted"`
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func expireLabel(days int) string {
	if days <= 0 {
		return "never"
	}
	return fmt.Sprintf("%d days", days)
}

func runShareCreate(c *Context) error {
	const usage = "usage: share create <repo> <path> [--expire-days N] [--share-code CODE] [--no-download|--upload]"
	if len(c.Args) != 2 || c.Args[0] == "" || c.Args[1] == "" {
		return Usagef(usage)
	}
	noDownload := c.Bool("no-download")
	upload := c.Bool("upload")
	if noDownload && upload {
		return Usagef("--no-download and --upload are mutually exclusive")
	}
	expire := c.Int("expire-days")
	if raw := c.Str("expire-days"); raw != "" && raw != "0" && expire == 0 {
		return Usagef("--expire-days must be a non-negative integer")
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	opts := api.ShareOpts{
		ExpireDays: expire,
		Password:   c.Str("share-code"),
		Permissions: map[string]bool{
			"can_download": !noDownload,
			"can_edit":     false,
			"can_upload":   upload,
		},
	}
	link, err := c.API.CreateShareLink(ctx, repo.ID, c.Args[1], opts)
	if err != nil {
		return err
	}
	if link == nil {
		return fmt.Errorf("empty share link response")
	}
	rows := [][]string{{
		link.Token,
		link.Link,
		expireLabel(link.ExpireDays),
		yesNo(link.HasPassword),
	}}
	return emitC(c, link, []string{"TOKEN", "LINK", "EXPIRES", "PASSWORD"}, rows)
}

func runShareList(c *Context) error {
	const usage = "usage: share list <repo> [path]"
	if len(c.Args) < 1 || len(c.Args) > 2 || c.Args[0] == "" {
		return Usagef(usage)
	}
	path := ""
	if len(c.Args) == 2 {
		path = c.Args[1]
	}
	ctx := context.Background()
	repo, err := c.API.ResolveRepo(ctx, c.Args[0])
	if err != nil {
		return err
	}
	links, err := c.API.ListShareLinks(ctx, repo.ID, path)
	if err != nil {
		return err
	}
	if links == nil {
		links = []model.ShareLink{}
	}
	rows := make([][]string, 0, len(links))
	for _, l := range links {
		rows = append(rows, []string{
			l.Token,
			l.Name,
			l.Type,
			l.Path,
			expireLabel(l.ExpireDays),
			yesNo(l.HasPassword),
			fmt.Sprintf("%d", l.ViewCnt),
			fmt.Sprintf("%d", l.DownloadCnt),
		})
	}
	headers := []string{"TOKEN", "NAME", "TYPE", "PATH", "EXPIRES", "PASSWORD", "VIEWS", "DOWNLOADS"}
	return emitC(c, links, headers, rows)
}

func runShareRemove(c *Context) error {
	const usage = "usage: share rm <token>"
	if len(c.Args) != 1 || c.Args[0] == "" {
		return Usagef(usage)
	}
	token := c.Args[0]
	if err := c.API.DeleteShareLink(context.Background(), token); err != nil {
		return err
	}
	result := shareRemoveResult{Token: token, Deleted: true}
	return emitC(c, result, nil, [][]string{{"removed share link " + token}})
}

func runShareOpen(c *Context) error {
	const usage = "usage: share open <token>"
	if len(c.Args) != 1 || c.Args[0] == "" {
		return Usagef(usage)
	}
	token := c.Args[0]
	link, err := c.API.GetShareLink(context.Background(), token)
	if err != nil {
		var apiErr *api.Error
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			return fmt.Errorf("share link %q not found", token)
		}
		return err
	}
	if link == nil {
		return fmt.Errorf("share link %q not found", token)
	}
	rows := [][]string{{link.Token, link.Link, yesNo(link.HasPassword)}}
	return emitC(c, link, []string{"TOKEN", "LINK", "ENCRYPTED"}, rows)
}
