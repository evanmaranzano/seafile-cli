package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

type historyJSON struct {
	CommitID  string `json:"commit_id"`
	RevFileID string `json:"rev_file_id"`
	CTime     string `json:"ctime"`
	Size      int64  `json:"size"`
	Creator   string `json:"creator_name"`
	Desc      string `json:"description"`
}

type historyResp struct {
	Data            []historyJSON   `json:"data"`
	NextStartCommit json.RawMessage `json:"next_start_commit"`
}

// nextCommit decodes next_start_commit, which is false when there are no more
// pages and a commit ID otherwise.
func (r historyResp) nextCommit() string {
	raw := strings.TrimSpace(string(r.NextStartCommit))
	if raw == "" || raw == "false" || raw == "null" {
		return ""
	}
	var commit string
	if json.Unmarshal(r.NextStartCommit, &commit) != nil {
		return ""
	}
	return commit
}

// FileHistory returns a file's revisions, newest first.
//
// seahub's FileHistoryView reads the path from the "path" query parameter
// (the contract said "p"; the server would answer 400 with "p") and pages
// through history 50 entries at a time unless limit is raised. It returns
// next_start_commit, fed back as commit_id, so the whole history is read.
func (c *Client) FileHistory(ctx context.Context, repoID, filePath string) ([]model.HistoryEntry, error) {
	const pageSize = 100
	q := url.Values{
		"path":  {cleanPath(filePath)},
		"limit": {strconv.Itoa(pageSize)},
	}
	out := make([]model.HistoryEntry, 0)
	for page := 0; page < 100; page++ {
		var r historyResp
		if err := c.doJSON(ctx, http.MethodGet, "/api/v2.1/repos/"+repoID+"/file/history/", q, nil, "", &r); err != nil {
			// A continuation commit can predate the file (it was added or
			// renamed later); the server answers 404. Keep the pages read so
			// far instead of failing a history that is otherwise complete.
			var apiErr *Error
			if page > 0 && errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
				break
			}
			return nil, err
		}
		for _, it := range r.Data {
			out = append(out, model.HistoryEntry{
				CommitID:  it.CommitID,
				RevFileID: it.RevFileID,
				MTime:     parseAPITime(it.CTime),
				Size:      it.Size,
				Creator:   it.Creator,
				Desc:      it.Desc,
			})
		}
		next := r.nextCommit()
		if next == "" {
			break
		}
		q.Set("commit_id", next)
	}
	return out, nil
}
