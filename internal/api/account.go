package api

import (
	"context"
	"net/http"
	"net/url"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

type accountJSON struct {
	Email       string `json:"email"`
	Name        string `json:"name"`
	Usage       int64  `json:"usage"`
	Total       int64  `json:"total"`
	Institution string `json:"institution"`
}

// AccountInfo returns the signed-in user's profile and quota usage.
func (c *Client) AccountInfo(ctx context.Context) (*model.Account, error) {
	var a accountJSON
	if err := c.doJSON(ctx, http.MethodGet, "/api2/account/info/", nil, nil, "", &a); err != nil {
		return nil, err
	}
	return &model.Account{
		Email:       a.Email,
		Name:        a.Name,
		Usage:       a.Usage,
		Total:       a.Total,
		Institution: a.Institution,
	}, nil
}

// Quota returns the user's storage usage and total.
//
// Seafile has no /api/v2.1/accounts/{email}/quota/ route (checked against
// seahub master); the same numbers come from GET /api2/account/info/.
func (c *Client) Quota(ctx context.Context) (*model.Quota, error) {
	var a accountJSON
	if err := c.doJSON(ctx, http.MethodGet, "/api2/account/info/", nil, nil, "", &a); err != nil {
		return nil, err
	}
	return &model.Quota{Usage: a.Usage, Total: a.Total}, nil
}

type starredJSON struct {
	RepoID  string   `json:"repo_id"`
	Repo    string   `json:"repo_name"`
	Path    string   `json:"path"`
	ObjName string   `json:"obj_name"`
	IsDir   bool     `json:"is_dir"`
	MTime   flexTime `json:"mtime"`
}

type starredResp struct {
	List []starredJSON `json:"starred_item_list"`
}

// ListStarred returns the user's starred files and folders.
func (c *Client) ListStarred(ctx context.Context) ([]model.StarredItem, error) {
	var r starredResp
	if err := c.doJSON(ctx, http.MethodGet, "/api/v2.1/starred-items/", nil, nil, "", &r); err != nil {
		return nil, err
	}
	out := make([]model.StarredItem, 0, len(r.List))
	for _, it := range r.List {
		out = append(out, model.StarredItem{
			RepoID: it.RepoID,
			Repo:   it.Repo,
			Path:   it.Path,
			IsDir:  it.IsDir,
			MTime:  int64(it.MTime),
		})
	}
	return out, nil
}

// Star marks a file or folder as starred.
func (c *Client) Star(ctx context.Context, repoID, path string) error {
	return c.postJSON(ctx, "/api/v2.1/starred-items/", map[string]string{
		"repo_id": repoID,
		"path":    cleanPath(path),
	}, nil)
}

// Unstar removes a file or folder from the starred list.
func (c *Client) Unstar(ctx context.Context, repoID, path string) error {
	q := url.Values{
		"repo_id": {repoID},
		"path":    {cleanPath(path)},
	}
	return c.doJSON(ctx, http.MethodDelete, "/api/v2.1/starred-items/", q, nil, "", nil)
}
