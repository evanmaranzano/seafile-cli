package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func init() {
	Register(&Command{
		Domain:  "file",
		Name:    "list",
		Usage:   "file list <repo> [path] [-r]",
		Summary: "List a directory",
		Risk:    RiskRead,
		Flags: []Flag{
			{Name: "recursive", Short: "r", Type: FlagBool, Usage: "list subdirectories recursively"},
		},
		Run: runFileList,
	})
	Register(&Command{
		Domain:  "file",
		Name:    "stat",
		Usage:   "file stat <repo> <path>",
		Summary: "Show file metadata",
		Risk:    RiskRead,
		Run:     runFileStat,
	})
	Register(&Command{
		Domain:  "file",
		Name:    "download",
		Usage:   "file download <repo> <path> [-o out] [--force]",
		Summary: "Download a file",
		Risk:    RiskRead,
		Flags: []Flag{
			{Name: "output", Short: "o", Type: FlagString, Usage: "output file or directory (default: current directory)"},
			{Name: "force", Type: FlagBool, Usage: "overwrite an existing local file"},
		},
		Run: runFileDownload,
	})
	Register(&Command{
		Domain:  "file",
		Name:    "upload",
		Usage:   "file upload <local> <repo> [dir] [--replace]",
		Summary: "Upload a local file",
		Risk:    RiskWrite,
		Flags: []Flag{
			{Name: "replace", Type: FlagBool, Usage: "overwrite an existing file with the same name"},
		},
		Run: runFileUpload,
	})
	Register(&Command{
		Domain:  "file",
		Name:    "mkdir",
		Usage:   "file mkdir <repo> <path>",
		Summary: "Create a directory",
		Risk:    RiskWrite,
		Run:     runFileMkdir,
	})
	Register(&Command{
		Domain:  "file",
		Name:    "rm",
		Usage:   "file rm <repo> <path> [--dir]",
		Summary: "Delete a file, or a directory with --dir",
		Risk:    RiskHighWrite,
		Flags: []Flag{
			{Name: "dir", Type: FlagBool, Usage: "delete a directory recursively"},
		},
		Run: runFileRm,
	})
	Register(&Command{
		Domain:  "file",
		Name:    "mv",
		Usage:   "file mv <repo> <path> <new-name>",
		Summary: "Rename a file or directory",
		Risk:    RiskWrite,
		Run:     runFileMv,
	})
	Register(&Command{
		Domain:  "file",
		Name:    "move",
		Usage:   "file move <repo> <path> <dst-dir>",
		Summary: "Move a file or directory into another directory",
		Risk:    RiskWrite,
		Run:     runFileMove,
	})
}

// remotePath normalizes a Seafile path: the root is "/" and every path starts
// with a slash.
func remotePath(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

func runFileList(c *Context) error {
	if len(c.Args) < 1 || len(c.Args) > 2 {
		return Usagef("usage: seafile-cli file list <repo> [path] [-r]")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	dir := "/"
	if len(c.Args) == 2 {
		dir = remotePath(c.Args[1])
	}
	entries, err := c.API.ListDir(context.Background(), repo.ID, dir, c.Bool("recursive"))
	if c.DryRun && err != nil {
		// The request was already printed; keep dry-run at exit 0.
		return nil
	}
	if err != nil {
		return err
	}
	if entries == nil {
		entries = []model.Dirent{}
	}
	rows := make([][]string, 0, len(entries))
	for _, e := range entries {
		size := "-"
		if e.Type == "file" {
			size = cli.Bytes(e.Size)
		}
		rows = append(rows, []string{e.Type, e.Name, size, cli.Time(e.MTime), e.ID})
	}
	if len(rows) == 0 && c.JQ == "" && !c.JSON {
		_, err := fmt.Fprintln(c.Out, "(empty)")
		return err
	}
	return cli.Emit(c.Out, c.JSON, c.JQ, entries, []string{"TYPE", "NAME", "SIZE", "MODIFIED", "ID"}, rows)
}

func runFileStat(c *Context) error {
	if len(c.Args) != 2 || c.Args[1] == "" {
		return Usagef("usage: seafile-cli file stat <repo> <path>")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	filePath := remotePath(c.Args[1])
	meta, err := c.API.FileMeta(context.Background(), repo.ID, filePath)
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if meta == nil {
		return fmt.Errorf("file stat %q: empty response", filePath)
	}
	rows := [][]string{{
		meta.Name,
		cli.Bytes(meta.Size),
		cli.Time(meta.MTime),
		meta.ID,
		meta.RepoID,
		meta.Path,
	}}
	return cli.Emit(c.Out, c.JSON, c.JQ, meta, []string{"NAME", "SIZE", "MODIFIED", "ID", "REPO", "PATH"}, rows)
}

func runFileDownload(c *Context) error {
	if len(c.Args) != 2 || c.Args[1] == "" {
		return Usagef("usage: seafile-cli file download <repo> <path> [-o out] [--force]")
	}
	filePath := remotePath(c.Args[1])
	base := path.Base(filePath)
	if base == "." || base == "/" || base == "" {
		return Usagef("download path must name a file: %q", c.Args[1])
	}
	target, err := downloadTarget(c.Str("output"), base)
	if err != nil {
		return err
	}
	force := c.Bool("force")
	if !c.DryRun && !force {
		if _, err := os.Lstat(target); err == nil {
			return Usagef("refusing to overwrite %s: pass --force to replace it", target)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("check download target: %w", err)
		}
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	if c.DryRun {
		_ = c.API.Download(context.Background(), repo.ID, filePath, io.Discard)
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".seafile-cli-dl-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()
	if err := c.API.Download(context.Background(), repo.ID, filePath, tmp); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := publishDownload(tmpName, target, force); err != nil {
		return err
	}
	if force {
		// The temp file was renamed onto target; keep the deferred cleanup
		// from touching a path that no longer exists.
		committed = true
	}
	var size int64
	if fi, err := os.Stat(target); err == nil {
		size = fi.Size()
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"path":  target,
			"bytes": size,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "downloaded %s (%s)\n", target, cli.Bytes(size))
	return nil
}

func runFileUpload(c *Context) error {
	if len(c.Args) < 2 || len(c.Args) > 3 {
		return Usagef("usage: seafile-cli file upload <local> <repo> [dir] [--replace]")
	}
	local := c.Args[0]
	info, err := os.Stat(local)
	if err != nil {
		return fmt.Errorf("local file: %w", err)
	}
	if info.IsDir() {
		return Usagef("upload expects a file, not a directory: %s", local)
	}
	dir := "/"
	if len(c.Args) == 3 {
		dir = remotePath(c.Args[2])
	}
	repo, err := repoFor(c, c.Args[1])
	if err != nil {
		return err
	}
	meta, err := c.API.Upload(context.Background(), repo.ID, dir, local, c.Bool("replace"))
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if meta == nil {
		return fmt.Errorf("upload %s: empty response", local)
	}
	rows := [][]string{{
		meta.Name,
		cli.Bytes(meta.Size),
		cli.Time(meta.MTime),
		meta.ID,
		meta.Path,
	}}
	return cli.Emit(c.Out, c.JSON, c.JQ, meta, []string{"NAME", "SIZE", "MODIFIED", "ID", "PATH"}, rows)
}

func runFileMkdir(c *Context) error {
	if len(c.Args) != 2 || c.Args[1] == "" {
		return Usagef("usage: seafile-cli file mkdir <repo> <path>")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	dir := remotePath(c.Args[1])
	err = c.API.Mkdir(context.Background(), repo.ID, dir)
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"repo_id": repo.ID,
			"path":    dir,
			"created": true,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "created directory %s in %s\n", dir, repo.Name)
	return nil
}

func runFileRm(c *Context) error {
	if len(c.Args) != 2 || c.Args[1] == "" {
		return Usagef("usage: seafile-cli file rm <repo> <path> [--dir]")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	filePath := remotePath(c.Args[1])
	isDir := c.Bool("dir")
	if isDir {
		err = c.API.RemoveDir(context.Background(), repo.ID, filePath)
	} else {
		err = c.API.RemoveFile(context.Background(), repo.ID, filePath)
	}
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	kind := "file"
	if isDir {
		kind = "directory"
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"repo_id":   repo.ID,
			"path":      filePath,
			"directory": isDir,
			"removed":   true,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "removed %s %s from %s\n", kind, filePath, repo.Name)
	return nil
}

func runFileMv(c *Context) error {
	if len(c.Args) != 3 || c.Args[1] == "" || c.Args[2] == "" {
		return Usagef("usage: seafile-cli file mv <repo> <path> <new-name>")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	filePath := remotePath(c.Args[1])
	newName := c.Args[2]
	err = c.API.Rename(context.Background(), repo.ID, filePath, newName)
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"repo_id": repo.ID,
			"path":    filePath,
			"name":    newName,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "renamed %s to %s in %s\n", filePath, newName, repo.Name)
	return nil
}

func runFileMove(c *Context) error {
	if len(c.Args) != 3 || c.Args[1] == "" || c.Args[2] == "" {
		return Usagef("usage: seafile-cli file move <repo> <path> <dst-dir>")
	}
	repo, err := repoFor(c, c.Args[0])
	if err != nil {
		return err
	}
	filePath := remotePath(c.Args[1])
	dstDir := remotePath(c.Args[2])
	err = c.API.Move(context.Background(), repo.ID, filePath, dstDir)
	if c.DryRun {
		return nil
	}
	if err != nil {
		return err
	}
	if c.JSON || c.JQ != "" {
		return cli.Emit(c.Out, c.JSON, c.JQ, map[string]any{
			"repo_id": repo.ID,
			"path":    filePath,
			"dst_dir": dstDir,
		}, nil, nil)
	}
	fmt.Fprintf(c.Out, "moved %s to %s in %s\n", filePath, dstDir, repo.Name)
	return nil
}

// downloadTarget picks the local path for a downloaded file. An empty -o means
// the current directory; an -o that is a directory gets the remote base name.
func downloadTarget(output, base string) (string, error) {
	if output == "" {
		return base, nil
	}
	if strings.HasSuffix(output, "/") || strings.HasSuffix(output, string(os.PathSeparator)) {
		return filepath.Join(output, base), nil
	}
	if info, err := os.Stat(output); err == nil && info.IsDir() {
		return filepath.Join(output, base), nil
	}
	return output, nil
}

// publishDownload puts a completed temp file at target. Without force the
// target must not exist; os.Link creates the final path atomically and fails
// when it already exists, so a file that appears after the caller's pre-check
// is still never overwritten. Filesystems without hard links fall back to an
// exclusive create.
func publishDownload(tmpName, target string, force bool) error {
	if force {
		if err := os.Rename(tmpName, target); err != nil {
			return fmt.Errorf("save %s: %w", target, err)
		}
		return nil
	}
	linkErr := os.Link(tmpName, target)
	if linkErr == nil {
		return nil
	}
	if errors.Is(linkErr, os.ErrExist) {
		return Usagef("refusing to overwrite %s: pass --force to replace it", target)
	}
	src, err := os.Open(tmpName)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return Usagef("refusing to overwrite %s: pass --force to replace it", target)
		}
		return fmt.Errorf("save %s: %w", target, err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(target)
		return fmt.Errorf("save %s: %w", target, err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(target)
		return fmt.Errorf("save %s: %w", target, err)
	}
	return nil
}
