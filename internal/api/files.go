package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

type direntJSON struct {
	Type       string `json:"type"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	MTime      int64  `json:"mtime"`
	ID         string `json:"id"`
	Permission string `json:"permission"`
}

// ListDir lists a directory. recursive asks for all descendants.
func (c *Client) ListDir(ctx context.Context, repoID, dirPath string, recursive bool) ([]model.Dirent, error) {
	rec := "0"
	if recursive {
		rec = "1"
	}
	q := url.Values{
		"p":         {cleanDir(dirPath)},
		"recursive": {rec},
	}
	var rows []direntJSON
	if err := c.doJSON(ctx, http.MethodGet, "/api2/repos/"+repoID+"/dir/", q, nil, "", &rows); err != nil {
		return nil, err
	}
	out := make([]model.Dirent, 0, len(rows))
	for _, r := range rows {
		out = append(out, model.Dirent{
			Type:       r.Type,
			Name:       r.Name,
			Size:       r.Size,
			MTime:      r.MTime,
			ID:         r.ID,
			Permission: r.Permission,
		})
	}
	return out, nil
}

type fileDetailJSON struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
	ID    string `json:"id"`
}

// FileMeta returns a single file's metadata.
func (c *Client) FileMeta(ctx context.Context, repoID, filePath string) (*model.FileMeta, error) {
	q := url.Values{"p": {cleanPath(filePath)}}
	var r fileDetailJSON
	if err := c.doJSON(ctx, http.MethodGet, "/api2/repos/"+repoID+"/file/detail/", q, nil, "", &r); err != nil {
		return nil, err
	}
	return &model.FileMeta{
		Name:   r.Name,
		Size:   r.Size,
		MTime:  r.MTime,
		ID:     r.ID,
		RepoID: repoID,
		Path:   cleanPath(filePath),
	}, nil
}

// Download streams a file into w. Seafile answers with a JSON download URL on
// the file server; a raw body is streamed directly.
func (c *Client) Download(ctx context.Context, repoID, filePath string, w io.Writer) error {
	q := url.Values{"p": {cleanPath(filePath)}, "dl": {"1"}}
	req, err := c.newRequest(ctx, http.MethodGet, "/api2/repos/"+repoID+"/file/", q, nil, "")
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if c.dryRun {
		return nil
	}
	if isRedirectStatus(resp.StatusCode) {
		// Some deployments answer the dl=1 form with a redirect to the file
		// server instead of the JSON link.
		loc := resp.Header.Get("Location")
		if loc == "" {
			return fmt.Errorf("download redirect without Location")
		}
		next, err := resolveURL(req.URL.String(), loc)
		if err != nil {
			return err
		}
		return c.streamURL(ctx, next, w)
	}
	if err := c.check(resp, req); err != nil {
		return err
	}

	// A JSON download-link response is a quoted URL; any other body is the
	// file itself and must be written verbatim (even if it starts with '"').
	contentType := resp.Header.Get("Content-Type")
	disposition := strings.ToLower(resp.Header.Get("Content-Disposition"))
	if strings.Contains(contentType, "application/json") && !strings.Contains(disposition, "attachment") {
		br := bufio.NewReader(resp.Body)
		first, err := br.Peek(1)
		if err == nil && len(first) == 1 && first[0] == '"' {
			var link string
			if err := json.NewDecoder(br).Decode(&link); err != nil {
				return fmt.Errorf("decode download link: %w", err)
			}
			return c.streamURL(ctx, link, w)
		}
		_, err = io.Copy(w, br)
		return err
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

// streamURL fetches a file-server URL, following redirects, without the
// account token (the URL carries its own access token).
func (c *Client) streamURL(ctx context.Context, rawURL string, w io.Writer) error {
	u := rawURL
	for i := 0; i < 10; i++ {
		req, err := c.newRawRequest(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		resp, err := c.do(req)
		if err != nil {
			return err
		}
		if isRedirectStatus(resp.StatusCode) {
			loc := resp.Header.Get("Location")
			resp.Body.Close()
			if loc == "" {
				return fmt.Errorf("download redirect from %s without Location", sanitizeURL(u))
			}
			next, err := resolveURL(u, loc)
			if err != nil {
				return err
			}
			u = next
			continue
		}
		if err := c.check(resp, req); err != nil {
			resp.Body.Close()
			return err
		}
		_, err = io.Copy(w, resp.Body)
		resp.Body.Close()
		return err
	}
	return fmt.Errorf("download %s: too many redirects", sanitizeURL(rawURL))
}

// Upload uploads localPath into dir. Seafile issues a file-server upload link
// first; the multipart POST follows it, then the new file's metadata is read.
func (c *Client) Upload(ctx context.Context, repoID, dir, localPath string, replace bool) (*model.FileMeta, error) {
	parentDir := cleanDir(dir)
	name := filepath.Base(localPath)

	q := url.Values{"p": {parentDir}}
	req, err := c.newRequest(ctx, http.MethodGet, "/api2/repos/"+repoID+"/upload-link/", q, nil, "")
	if err != nil {
		return nil, err
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := c.check(resp, req); err != nil {
		return nil, err
	}

	if c.dryRun {
		// Nothing is sent; log the POST that a real run would make.
		fake, err := c.newRawRequest(ctx, http.MethodPost, c.server+"/seafhttp/upload-api/(dry-run)", nil)
		if err != nil {
			return nil, err
		}
		fresp, err := c.do(fake)
		if err != nil {
			return nil, err
		}
		fresp.Body.Close()
		return c.FileMeta(ctx, repoID, path.Join(parentDir, name))
	}

	var link string
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(body))
	if strings.HasPrefix(raw, `"`) {
		if err := json.Unmarshal(body, &link); err != nil {
			return nil, fmt.Errorf("decode upload link: %w", err)
		}
	} else {
		link = raw
	}
	if link == "" {
		return nil, fmt.Errorf("upload link for %s is empty", parentDir)
	}

	tmp, err := os.CreateTemp("", "seafile-cli-upload-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()

	mw := multipart.NewWriter(tmp)
	if err := mw.WriteField("parent_dir", parentDir); err != nil {
		return nil, err
	}
	// Do not send relative_path: the file server treats it as a directory
	// prefix and would create <parent_dir>/<name>/<name> instead of a file.
	replaceValue := "0"
	if replace {
		replaceValue = "1"
	}
	if err := mw.WriteField("replace", replaceValue); err != nil {
		return nil, err
	}
	src, err := os.Open(localPath)
	if err != nil {
		return nil, err
	}
	dst, err := mw.CreateFormFile("file", name)
	if err != nil {
		src.Close()
		return nil, err
	}
	if _, err := io.Copy(dst, src); err != nil {
		src.Close()
		return nil, err
	}
	if err := src.Close(); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	size, err := tmp.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	ret, err := c.uploadPost(ctx, withRetJSON(link), tmp, size, mw.FormDataContentType())
	if err != nil {
		return nil, err
	}
	remoteName := name
	if renamed := uploadedName(ret); renamed != "" {
		remoteName = renamed
	}
	return c.FileMeta(ctx, repoID, path.Join(parentDir, remoteName))
}

// withRetJSON asks seafhttp for the full upload result, which carries the file
// name the server actually stored (it appends " (1)" to a duplicate name).
func withRetJSON(link string) string {
	sep := "?"
	if strings.Contains(link, "?") {
		sep = "&"
	}
	return link + sep + "ret-json=1"
}

// uploadedName extracts the stored name from a ret-json upload response. Older
// servers answer with a bare file id, and a plain name-less response keeps the
// caller's requested name.
func uploadedName(body []byte) string {
	clean := func(name string) string {
		base := path.Base(name)
		if base == "." || base == "/" || base == "" {
			return ""
		}
		return base
	}
	var items []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &items); err == nil {
		for _, it := range items {
			if name := clean(it.Name); name != "" {
				return name
			}
		}
		return ""
	}
	var one struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &one); err == nil {
		return clean(one.Name)
	}
	return ""
}

// uploadPost POSTs the prepared multipart body to the file server, re-posting
// on redirects (seafhttp answers 301/308 to its canonical address), and returns
// the final response body.
func (c *Client) uploadPost(ctx context.Context, link string, body *os.File, size int64, contentType string) ([]byte, error) {
	u := link
	for attempt := 0; attempt < 5; attempt++ {
		if _, err := body.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		req, err := c.newRawRequest(ctx, http.MethodPost, u, io.NopCloser(body))
		if err != nil {
			return nil, err
		}
		req.ContentLength = size
		req.Header.Set("Content-Type", contentType)
		resp, err := c.do(req)
		if err != nil {
			return nil, err
		}
		if isRedirectStatus(resp.StatusCode) {
			loc := resp.Header.Get("Location")
			resp.Body.Close()
			if loc == "" {
				return nil, fmt.Errorf("upload redirect from %s without Location", sanitizeURL(u))
			}
			next, err := resolveURL(u, loc)
			if err != nil {
				return nil, err
			}
			u = withRetJSON(next)
			continue
		}
		if err := c.check(resp, req); err != nil {
			resp.Body.Close()
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		return data, nil
	}
	return nil, fmt.Errorf("upload %s: too many redirects", sanitizeURL(link))
}

// Mkdir creates a directory, including missing parents.
func (c *Client) Mkdir(ctx context.Context, repoID, dirPath string) error {
	q := url.Values{"p": {cleanDir(dirPath)}}
	form := url.Values{"operation": {"mkdir"}, "create_parents": {"true"}}
	return c.postForm(ctx, "/api2/repos/"+repoID+"/dir/", q, form, nil)
}

// RemoveDir deletes a directory.
func (c *Client) RemoveDir(ctx context.Context, repoID, dirPath string) error {
	q := url.Values{"p": {cleanDir(dirPath)}}
	return c.doJSON(ctx, http.MethodDelete, "/api2/repos/"+repoID+"/dir/", q, nil, "", nil)
}

// RemoveFile deletes a file.
func (c *Client) RemoveFile(ctx context.Context, repoID, filePath string) error {
	q := url.Values{"p": {cleanPath(filePath)}}
	return c.doJSON(ctx, http.MethodDelete, "/api2/repos/"+repoID+"/file/", q, nil, "", nil)
}

// isDirPath decides whether p is a directory by asking for file metadata.
func (c *Client) isDirPath(ctx context.Context, repoID, p string) (bool, error) {
	_, err := c.FileMeta(ctx, repoID, p)
	if err == nil {
		return false, nil
	}
	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return true, nil
	}
	return false, err
}

// Rename renames a file or directory; Seafile has separate endpoints for each.
func (c *Client) Rename(ctx context.Context, repoID, filePath, newName string) error {
	p := cleanPath(filePath)
	q := url.Values{"p": {p}}
	form := url.Values{"operation": {"rename"}, "newname": {newName}}
	isDir, err := c.isDirPath(ctx, repoID, p)
	if err != nil {
		return err
	}
	if isDir {
		return c.postFormStatus(ctx, "/api2/repos/"+repoID+"/dir/", q, form)
	}
	return c.postFormStatus(ctx, "/api2/repos/"+repoID+"/file/", q, form)
}

// postFormStatus treats a redirect as success: file rename/move answer 301
// with a Location, directory rename answers 200.
func (c *Client) postFormStatus(ctx context.Context, endpoint string, q, form url.Values) error {
	req, err := c.newRequest(ctx, http.MethodPost, endpoint, q, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if isRedirectStatus(resp.StatusCode) {
		if resp.Header.Get("Location") == "" {
			return &Error{Status: resp.StatusCode, Method: req.Method, URL: sanitizeURL(req.URL.String()), Msg: "redirect without Location"}
		}
		return nil
	}
	return c.check(resp, req)
}

type batchMoveResult struct {
	Success []json.RawMessage `json:"success"`
	Failed  []struct {
		ErrorMsg string `json:"error_msg"`
	} `json:"failed"`
}

// Move moves a file (api2 file operation) or a directory (v2.1 batch move,
// since api2 directory move is disabled in seahub).
func (c *Client) Move(ctx context.Context, repoID, filePath, dstDir string) error {
	p := cleanPath(filePath)
	dst := cleanDir(dstDir)
	isDir, err := c.isDirPath(ctx, repoID, p)
	if err != nil {
		return err
	}
	if !isDir {
		q := url.Values{"p": {p}}
		form := url.Values{
			"operation": {"move"},
			"dst_repo":  {repoID},
			"dst_dir":   {dst},
		}
		return c.postFormStatus(ctx, "/api2/repos/"+repoID+"/file/", q, form)
	}

	payload := map[string]any{
		"src_repo_id": repoID,
		"dst_repo_id": repoID,
		"paths": []map[string]string{
			{"src_path": p, "dst_path": dst},
		},
	}
	var res batchMoveResult
	if err := c.postJSON(ctx, "/api/v2.1/repos/batch-move-item/", payload, &res); err != nil {
		return err
	}
	if len(res.Failed) > 0 {
		msg := res.Failed[0].ErrorMsg
		if msg == "" {
			msg = "move failed"
		}
		return fmt.Errorf("move %s to %s: %s", p, dst, msg)
	}
	if len(res.Success) == 0 {
		return fmt.Errorf("move %s to %s: server reported no result", p, dst)
	}
	return nil
}
