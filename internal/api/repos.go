package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

type repoJSON struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Owner      string `json:"owner"`
	Size       int64  `json:"size"`
	MTime      int64  `json:"mtime"`
	Encrypted  bool   `json:"encrypted"`
	Permission string `json:"permission"`
}

func (r repoJSON) model() model.Repo {
	return model.Repo{
		ID:         r.ID,
		Name:       r.Name,
		Type:       r.Type,
		Owner:      r.Owner,
		Size:       r.Size,
		Modified:   r.MTime,
		Encrypted:  r.Encrypted,
		Permission: r.Permission,
	}
}

// ListRepos lists libraries. typ is "", "mine", "shared" or "group".
func (c *Client) ListRepos(ctx context.Context, typ string) ([]model.Repo, error) {
	var q url.Values
	if typ != "" {
		q = url.Values{"type": {typ}}
	}
	var rows []repoJSON
	if err := c.doJSON(ctx, http.MethodGet, "/api2/repos/", q, nil, "", &rows); err != nil {
		return nil, err
	}
	// The server can list the same library twice (for example as both "repo"
	// and "grepo"); keep the first entry per ID so a name resolves uniquely.
	out := make([]model.Repo, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, r := range rows {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		out = append(out, r.model())
	}
	return out, nil
}

// ResolveRepo finds a library by exact 36-char ID, exact name
// (case-insensitive), or a unique case-insensitive substring.
func (c *Client) ResolveRepo(ctx context.Context, nameOrID string) (*model.Repo, error) {
	repos, err := c.ListRepos(ctx, "")
	if err != nil {
		return nil, err
	}
	if len(nameOrID) == 36 {
		for i := range repos {
			if repos[i].ID == nameOrID {
				return &repos[i], nil
			}
		}
	}

	var exact []model.Repo
	for _, r := range repos {
		if strings.EqualFold(r.Name, nameOrID) {
			exact = append(exact, r)
		}
	}
	switch len(exact) {
	case 1:
		return &exact[0], nil
	case 0:
	default:
		return nil, fmt.Errorf("repository %q matches multiple libraries: %s", nameOrID, repoList(exact))
	}

	needle := strings.ToLower(nameOrID)
	var partial []model.Repo
	for _, r := range repos {
		if strings.Contains(strings.ToLower(r.Name), needle) {
			partial = append(partial, r)
		}
	}
	switch len(partial) {
	case 1:
		return &partial[0], nil
	case 0:
		if c.dryRun {
			// Dry runs never see the real library list; a placeholder lets the
			// command print its remaining requests and exit 0.
			return &model.Repo{ID: nameOrID, Name: nameOrID, Type: "repo", Permission: "rw"}, nil
		}
		if len(repos) == 0 {
			return nil, fmt.Errorf("repository %q not found: no libraries visible to this account", nameOrID)
		}
		return nil, fmt.Errorf("repository %q not found; available: %s", nameOrID, repoList(repos))
	default:
		return nil, fmt.Errorf("repository %q is ambiguous; candidates: %s", nameOrID, repoList(partial))
	}
}

// repoList renders repositories as "name (id)" pairs for error messages.
func repoList(repos []model.Repo) string {
	const max = 20
	names := make([]string, 0, len(repos))
	for i, r := range repos {
		if i == max {
			names = append(names, fmt.Sprintf("... and %d more", len(repos)-max))
			break
		}
		names = append(names, fmt.Sprintf("%s (%s)", r.Name, r.ID))
	}
	return strings.Join(names, ", ")
}

// RepoInfo returns one library's metadata.
func (c *Client) RepoInfo(ctx context.Context, repoID string) (*model.Repo, error) {
	var r repoJSON
	if err := c.doJSON(ctx, http.MethodGet, "/api2/repos/"+repoID+"/", nil, nil, "", &r); err != nil {
		return nil, err
	}
	m := r.model()
	return &m, nil
}

type createRepoJSON struct {
	RepoID    string `json:"repo_id"`
	RepoName  string `json:"repo_name"`
	RepoSize  int64  `json:"repo_size"`
	MTime     int64  `json:"mtime"`
	Encrypted any    `json:"encrypted"`
	Email     string `json:"email"`
}

// CreateRepo creates a library. Seafile answers with the library's sync info,
// not the library object, so the model is built from those fields.
func (c *Client) CreateRepo(ctx context.Context, name, desc string) (*model.Repo, error) {
	form := url.Values{"name": {name}, "desc": {desc}}
	var r createRepoJSON
	if err := c.postForm(ctx, "/api2/repos/", nil, form, &r); err != nil {
		return nil, err
	}
	enc := false
	switch v := r.Encrypted.(type) {
	case float64:
		enc = v != 0
	case string:
		enc = v != "" && v != "0"
	case bool:
		enc = v
	}
	return &model.Repo{
		ID:         r.RepoID,
		Name:       r.RepoName,
		Type:       "repo",
		Owner:      r.Email,
		Size:       r.RepoSize,
		Modified:   r.MTime,
		Encrypted:  enc,
		Permission: "rw",
	}, nil
}

// RenameRepo renames a library.
func (c *Client) RenameRepo(ctx context.Context, repoID, newName string) error {
	q := url.Values{"op": {"rename"}}
	form := url.Values{"repo_name": {newName}}
	return c.postForm(ctx, "/api2/repos/"+repoID+"/", q, form, nil)
}

// DeleteRepo deletes a library.
func (c *Client) DeleteRepo(ctx context.Context, repoID string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api2/repos/"+repoID+"/", nil, nil, "", nil)
}
