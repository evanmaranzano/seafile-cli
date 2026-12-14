// Package api is the Seafile Web API v2.1 client.
// The interface below is the frozen contract between the client and the commands.
package api

import (
	"context"
	"fmt"
	"io"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

// Options configures a Client.
type Options struct {
	Server    string // e.g. https://seafile.example.com
	Token     string // account auth token
	DryRun    bool   // print each request instead of sending it
	Verbose   bool   // log requests to Log
	UserAgent string
	Log       io.Writer // verbose and dry-run lines; defaults to os.Stderr
}

// New returns a Client for these options. Implemented in client.go.

// ShareOpts are the options for creating a share link.
type ShareOpts struct {
	ExpireDays  int
	Password    string
	Permissions map[string]bool // {"can_download":true,"can_edit":false,"can_upload":false}
}

// API is the full client surface the commands may use.
type API interface {
	Ping(ctx context.Context) error
	AccountInfo(ctx context.Context) (*model.Account, error)
	Quota(ctx context.Context) (*model.Quota, error)

	ListRepos(ctx context.Context, typ string) ([]model.Repo, error)
	ResolveRepo(ctx context.Context, nameOrID string) (*model.Repo, error)
	RepoInfo(ctx context.Context, repoID string) (*model.Repo, error)
	CreateRepo(ctx context.Context, name, desc string) (*model.Repo, error)
	RenameRepo(ctx context.Context, repoID, newName string) error
	DeleteRepo(ctx context.Context, repoID string) error

	ListDir(ctx context.Context, repoID, path string, recursive bool) ([]model.Dirent, error)
	FileMeta(ctx context.Context, repoID, path string) (*model.FileMeta, error)
	Download(ctx context.Context, repoID, path string, w io.Writer) error
	Upload(ctx context.Context, repoID, dir, localPath string, replace bool) (*model.FileMeta, error)
	Mkdir(ctx context.Context, repoID, path string) error
	RemoveDir(ctx context.Context, repoID, path string) error
	RemoveFile(ctx context.Context, repoID, path string) error
	Rename(ctx context.Context, repoID, path, newName string) error
	Move(ctx context.Context, repoID, path, dstDir string) error

	Search(ctx context.Context, keyword, repoID string) ([]model.SearchHit, error)

	ListShareLinks(ctx context.Context, repoID, path string) ([]model.ShareLink, error)
	GetShareLink(ctx context.Context, token string) (*model.ShareLink, error)
	CreateShareLink(ctx context.Context, repoID, path string, opts ShareOpts) (*model.ShareLink, error)
	DeleteShareLink(ctx context.Context, token string) error

	ListStarred(ctx context.Context) ([]model.StarredItem, error)
	Star(ctx context.Context, repoID, path string) error
	Unstar(ctx context.Context, repoID, path string) error

	FileHistory(ctx context.Context, repoID, path string) ([]model.HistoryEntry, error)

	TrashList(ctx context.Context, repoID string) ([]model.TrashEntry, error)
	TrashRestore(ctx context.Context, repoID, path string) error
	TrashClean(ctx context.Context, repoID string) error
}

// Error is a non-2xx response from Seafile.
type Error struct {
	Status int
	Method string
	URL    string
	Msg    string
}

func (e *Error) Error() string {
	if e.Msg != "" {
		return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.URL, e.Status, e.Msg)
	}
	return fmt.Sprintf("%s %s: HTTP %d", e.Method, e.URL, e.Status)
}
