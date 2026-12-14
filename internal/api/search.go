package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

const (
	searchLegacyPageSize = 100
	searchMaxPages       = 100
	// The per-library fallback is bounded so a large account cannot turn one
	// search into an unbounded fan-out.
	searchFallbackMaxRepos = 200
	searchFallbackMaxHits  = 500
)

type searchFileJSON struct {
	Path  string    `json:"path"`
	Size  flexInt64 `json:"size"`
	MTime flexTime  `json:"mtime"`
	Type  string    `json:"type"`
}

type searchFileResp struct {
	Data []searchFileJSON `json:"data"`
}

type searchLegacyJSON struct {
	RepoID   string    `json:"repo_id"`
	RepoName string    `json:"repo_name"`
	FullPath string    `json:"fullpath"`
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Size     flexInt64 `json:"size"`
	MTime    flexTime  `json:"mtime"`
	IsDir    bool      `json:"is_dir"`
}

type searchLegacyResp struct {
	Results []searchLegacyJSON `json:"results"`
}

// Search finds files by name. With a repoID it uses the v2.1 per-library
// endpoint. Without one it uses the cross-library /api2/search/; when the
// server denies that endpoint (community Seafile answers 403), it falls back
// to searching every visible library and merging the results.
func (c *Client) Search(ctx context.Context, keyword, repoID string) ([]model.SearchHit, error) {
	if repoID != "" {
		return c.searchInRepo(ctx, keyword, repoID)
	}
	hits, err := c.searchAllRepos(ctx, keyword)
	if err == nil {
		return hits, nil
	}
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden {
		return nil, err
	}
	return c.searchReposFallback(ctx, keyword)
}

// searchInRepo searches one library through /api/v2.1/search-file/.
func (c *Client) searchInRepo(ctx context.Context, keyword, repoID string) ([]model.SearchHit, error) {
	q := url.Values{"repo_id": {repoID}, "q": {keyword}}
	var r searchFileResp
	if err := c.doJSON(ctx, http.MethodGet, "/api/v2.1/search-file/", q, nil, "", &r); err != nil {
		return nil, err
	}
	out := make([]model.SearchHit, 0, len(r.Data))
	for _, it := range r.Data {
		p := cleanPath(it.Path)
		out = append(out, model.SearchHit{
			RepoID: repoID,
			Path:   p,
			Name:   path.Base(p),
			Size:   int64(it.Size),
			IsDir:  it.Type == "folder",
			MTime:  int64(it.MTime),
		})
	}
	return out, nil
}

// searchAllRepos searches across libraries through the legacy endpoint.
func (c *Client) searchAllRepos(ctx context.Context, keyword string) ([]model.SearchHit, error) {
	q := url.Values{"q": {keyword}, "per_page": {strconv.Itoa(searchLegacyPageSize)}}
	out := make([]model.SearchHit, 0)
	for page := 1; page <= searchMaxPages; page++ {
		q.Set("page", strconv.Itoa(page))
		var r searchLegacyResp
		if err := c.doJSON(ctx, http.MethodGet, "/api2/search/", q, nil, "", &r); err != nil {
			return nil, err
		}
		for _, it := range r.Results {
			p := it.FullPath
			if p == "" {
				p = it.Path
			}
			p = cleanPath(p)
			name := it.Name
			if name == "" {
				name = path.Base(p)
			}
			out = append(out, model.SearchHit{
				RepoID: it.RepoID,
				Repo:   it.RepoName,
				Path:   p,
				Name:   name,
				Size:   int64(it.Size),
				IsDir:  it.IsDir,
				MTime:  int64(it.MTime),
			})
		}
		if len(r.Results) < searchLegacyPageSize {
			break
		}
	}
	return out, nil
}

// searchReposFallback searches every visible library through the per-library
// endpoint and merges the hits, deduplicated by library and path. Libraries
// that refuse or hide the endpoint (403/404) are skipped so one restricted
// library cannot fail the whole search.
func (c *Client) searchReposFallback(ctx context.Context, keyword string) ([]model.SearchHit, error) {
	repos, err := c.ListRepos(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]model.SearchHit, 0)
	seen := make(map[string]bool)
	for i, repo := range repos {
		if i >= searchFallbackMaxRepos || len(out) >= searchFallbackMaxHits {
			break
		}
		hits, err := c.searchInRepo(ctx, keyword, repo.ID)
		if err != nil {
			var apiErr *Error
			if errors.As(err, &apiErr) &&
				(apiErr.Status == http.StatusForbidden || apiErr.Status == http.StatusNotFound) {
				continue
			}
			return nil, err
		}
		for _, h := range hits {
			h.RepoID = repo.ID
			if h.Repo == "" {
				h.Repo = repo.Name
			}
			key := h.RepoID + "\x00" + h.Path
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, h)
			if len(out) >= searchFallbackMaxHits {
				break
			}
		}
	}
	return out, nil
}
