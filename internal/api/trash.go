package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

type trashItemJSON struct {
	ParentDir   string    `json:"parent_dir"`
	ObjName     string    `json:"obj_name"`
	DeletedTime string    `json:"deleted_time"`
	IsDir       bool      `json:"is_dir"`
	Size        flexInt64 `json:"size"`
	ObjID       string    `json:"obj_id"`
	CommitID    string    `json:"commit_id"`
}

func (t trashItemJSON) fullPath() string {
	return path.Join(cleanDir(t.ParentDir), t.ObjName)
}

type trashResp struct {
	Data     []trashItemJSON `json:"data"`
	More     bool            `json:"more"`
	ScanStat *string         `json:"scan_stat"`
}

// listTrash reads every page of a library's trash and keeps the raw entries
// (TrashRestore needs their commit IDs).
func (c *Client) listTrash(ctx context.Context, repoID string) ([]trashItemJSON, error) {
	q := url.Values{"path": {"/"}}
	out := make([]trashItemJSON, 0)
	for page := 0; page < 100; page++ {
		var r trashResp
		if err := c.doJSON(ctx, http.MethodGet, "/api/v2.1/repos/"+repoID+"/trash/", q, nil, "", &r); err != nil {
			return nil, err
		}
		out = append(out, r.Data...)
		if !r.More || r.ScanStat == nil || *r.ScanStat == "" {
			break
		}
		q.Set("scan_stat", *r.ScanStat)
	}
	return out, nil
}

// TrashList lists a library's deleted files and directories.
func (c *Client) TrashList(ctx context.Context, repoID string) ([]model.TrashEntry, error) {
	items, err := c.listTrash(ctx, repoID)
	if err != nil {
		return nil, err
	}
	out := make([]model.TrashEntry, 0, len(items))
	for _, it := range items {
		out = append(out, model.TrashEntry{
			RepoID: repoID,
			Path:   it.fullPath(),
			Name:   it.ObjName,
			IsDir:  it.IsDir,
			MTime:  parseAPITime(it.DeletedTime),
			Size:   int64(it.Size),
		})
	}
	return out, nil
}

type revertResp struct {
	Success []json.RawMessage `json:"success"`
	Failed  []struct {
		Path     string `json:"path"`
		ErrorMsg string `json:"error_msg"`
	} `json:"failed"`
}

// TrashRestore restores one trash entry.
//
// seahub restores through POST /api/v2.1/repos/{id}/trash/revert-dirents/
// with the entry path and the commit ID recorded when it was deleted; the
// trash listing is consulted for that commit ID.
func (c *Client) TrashRestore(ctx context.Context, repoID, filePath string) error {
	target := cleanPath(filePath)

	if c.dryRun {
		form := url.Values{"path": {target}, "commit_id": {""}}
		return c.postForm(ctx, "/api/v2.1/repos/"+repoID+"/trash/revert-dirents/", nil, form, nil)
	}

	items, err := c.listTrash(ctx, repoID)
	if err != nil {
		return err
	}
	entryPath, commitID := "", ""
	for _, it := range items {
		if it.fullPath() == target {
			entryPath, commitID = it.fullPath(), it.CommitID
			break
		}
	}
	if commitID == "" {
		return fmt.Errorf("trash entry %q not found in library %s", target, repoID)
	}

	form := url.Values{"path": {entryPath}, "commit_id": {commitID}}
	var res revertResp
	if err := c.postForm(ctx, "/api/v2.1/repos/"+repoID+"/trash/revert-dirents/", nil, form, &res); err != nil {
		return err
	}
	if len(res.Failed) > 0 {
		msg := res.Failed[0].ErrorMsg
		if msg == "" {
			msg = "restore failed"
		}
		return fmt.Errorf("restore %s: %s", entryPath, msg)
	}
	if len(res.Success) == 0 {
		return fmt.Errorf("restore %s: server reported no result", entryPath)
	}
	return nil
}

// TrashClean empties a library's trash.
func (c *Client) TrashClean(ctx context.Context, repoID string) error {
	payload := map[string]int{"keep_days": 0}
	return c.doJSON(ctx, http.MethodDelete, "/api/v2.1/repos/"+repoID+"/trash/", nil, jsonReader(payload), "application/json", nil)
}
