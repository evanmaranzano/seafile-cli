package api

import (
	"context"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

type shareJSON struct {
	Token      string `json:"token"`
	Link       string `json:"link"`
	ObjName    string `json:"obj_name"`
	Path       string `json:"path"`
	RepoID     string `json:"repo_id"`
	IsDir      bool   `json:"is_dir"`
	ExpireDate string `json:"expire_date"`
	Passwd     any    `json:"passwd"`
	ViewCnt    int    `json:"view_cnt"`
	CTime      string `json:"ctime"`
}

func (s shareJSON) model() model.ShareLink {
	typ := "file"
	if s.IsDir {
		typ = "dir"
	}
	return model.ShareLink{
		Token:       s.Token,
		Link:        s.Link,
		Name:        s.ObjName,
		Type:        typ,
		Path:        s.Path,
		RepoID:      s.RepoID,
		ExpireDays:  daysUntil(s.ExpireDate),
		HasPassword: hasPassword(s.Passwd),
		ViewCnt:     s.ViewCnt,
		CreatedAt:   s.CTime,
	}
}

func hasPassword(v any) bool {
	switch t := v.(type) {
	case string:
		return t != ""
	case bool:
		return t
	case float64:
		return t != 0
	}
	return false
}

// daysUntil converts an expiry timestamp to whole days remaining.
func daysUntil(iso string) int {
	if iso == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return 0
	}
	days := int(math.Ceil(time.Until(t).Hours() / 24))
	if days < 0 {
		return 0
	}
	return days
}

// ListShareLinks lists the user's share links, optionally scoped to one
// library and path.
func (c *Client) ListShareLinks(ctx context.Context, repoID, dirPath string) ([]model.ShareLink, error) {
	const perPage = 100
	out := make([]model.ShareLink, 0)
	for page := 1; page <= 100; page++ {
		q := url.Values{
			"page":     {strconv.Itoa(page)},
			"per_page": {strconv.Itoa(perPage)},
		}
		if repoID != "" {
			q.Set("repo_id", repoID)
		}
		if dirPath != "" {
			q.Set("path", cleanPath(dirPath))
		}
		var rows []shareJSON
		if err := c.doJSON(ctx, http.MethodGet, "/api/v2.1/share-links/", q, nil, "", &rows); err != nil {
			return nil, err
		}
		for _, r := range rows {
			out = append(out, r.model())
		}
		if len(rows) < perPage {
			break
		}
	}
	return out, nil
}

// GetShareLink returns one share link by token.
func (c *Client) GetShareLink(ctx context.Context, token string) (*model.ShareLink, error) {
	var r shareJSON
	if err := c.doJSON(ctx, http.MethodGet, "/api/v2.1/share-links/"+url.PathEscape(token)+"/", nil, nil, "", &r); err != nil {
		return nil, err
	}
	m := r.model()
	return &m, nil
}

// CreateShareLink creates a share link for a file or directory.
func (c *Client) CreateShareLink(ctx context.Context, repoID, filePath string, opts ShareOpts) (*model.ShareLink, error) {
	payload := map[string]any{
		"repo_id": repoID,
		"path":    cleanPath(filePath),
	}
	if opts.ExpireDays > 0 {
		payload["expire_days"] = opts.ExpireDays
	}
	if opts.Password != "" {
		payload["passwd"] = opts.Password
	}
	if len(opts.Permissions) > 0 {
		payload["permissions"] = opts.Permissions
	}
	var r shareJSON
	if err := c.postJSON(ctx, "/api/v2.1/share-links/", payload, &r); err != nil {
		return nil, err
	}
	m := r.model()
	return &m, nil
}

// DeleteShareLink deletes a share link by token.
func (c *Client) DeleteShareLink(ctx context.Context, token string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/v2.1/share-links/"+token+"/", nil, nil, "", nil)
}
