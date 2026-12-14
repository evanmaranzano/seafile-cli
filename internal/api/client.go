package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Client implements API on top of the Seafile Web API.
type Client struct {
	server  string
	token   string
	ua      string
	hc      *http.Client
	log     io.Writer
	dryRun  bool
	verbose bool
}

// New returns a Client for these options.
func New(o Options) API {
	logw := o.Log
	if logw == nil {
		logw = os.Stderr
	}
	var rt http.RoundTripper = http.DefaultTransport
	if o.DryRun {
		rt = &dryRunTransport{log: logw}
	}
	ua := o.UserAgent
	if ua == "" {
		ua = "seafile-cli"
	}
	return &Client{
		server: strings.TrimRight(strings.TrimSpace(o.Server), "/"),
		token:  o.Token,
		ua:     ua,
		hc: &http.Client{
			Transport: rt,
			// Redirects are followed explicitly where they mean something
			// (downloads, upload links); elsewhere a 3xx is an error.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		log:     logw,
		dryRun:  o.DryRun,
		verbose: o.Verbose,
	}
}

// dryRunTransport logs each request and answers with an empty JSON value
// instead of sending anything.
type dryRunTransport struct {
	log io.Writer
}

func (t *dryRunTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	fmt.Fprintf(t.log, "[dry-run] %s %s\n", req.Method, sanitizeURL(req.URL.String()))
	if req.Body != nil {
		req.Body.Close()
	}
	body := "{}"
	if req.Method == http.MethodGet && isListEndpoint(req.URL.Path) {
		body = "[]"
	}
	header := make(http.Header)
	header.Set("Content-Type", "application/json")
	return &http.Response{
		Status:     "200 OK",
		StatusCode: http.StatusOK,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// isListEndpoint reports whether a GET response has a JSON array at the top level.
func isListEndpoint(p string) bool {
	return strings.HasSuffix(p, "/api2/repos/") ||
		strings.HasSuffix(p, "/dir/") ||
		strings.HasSuffix(p, "/share-links/")
}

func (c *Client) newRequest(ctx context.Context, method, path string, q url.Values, body io.Reader, contentType string) (*http.Request, error) {
	u := c.server + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Token "+c.token)
	req.Header.Set("User-Agent", c.ua)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return req, nil
}

// newRawRequest builds a request for a file-server URL. The file server
// authenticates by URL token; only a same-origin URL gets the account token.
func (c *Client) newRawRequest(ctx context.Context, method, rawURL string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.ua)
	if c.sameOrigin(rawURL) {
		req.Header.Set("Authorization", "Token "+c.token)
	}
	return req, nil
}

func (c *Client) sameOrigin(rawURL string) bool {
	base, err := url.Parse(c.server)
	if err != nil {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return base.Scheme == u.Scheme && base.Host == u.Host
}

func (c *Client) do(req *http.Request) (*http.Response, error) {
	resp, err := c.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return nil, &url.Error{Op: ue.Op, URL: sanitizeURL(ue.URL), Err: ue.Err}
		}
		return nil, err
	}
	if c.verbose {
		fmt.Fprintf(c.log, "[http] %s %s -> %d\n", req.Method, sanitizeURL(req.URL.String()), resp.StatusCode)
	}
	return resp, nil
}

// check maps a non-2xx response to *Error.
func (c *Client) check(resp *http.Response, req *http.Request) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return &Error{
		Status: resp.StatusCode,
		Method: req.Method,
		URL:    sanitizeURL(req.URL.String()),
		Msg:    redactToken(readErrorMessage(resp.Body), c.token),
	}
}

// redactToken removes the account token from a server message before it is
// shown in an error. An empty token leaves the message unchanged.
func redactToken(text, token string) string {
	if token == "" {
		return text
	}
	for _, form := range []string{token, url.QueryEscape(token), url.PathEscape(token)} {
		if form != "" {
			text = strings.ReplaceAll(text, form, "***")
		}
	}
	return text
}

// sanitizeURL redacts access tokens embedded in URL paths (file-server upload
// and download URLs, share-link tokens), so logs and errors never print them.
func sanitizeURL(raw string) string {
	for _, marker := range []string{"/upload-api/", "/files/", "/api/v2.1/share-links/"} {
		i := strings.Index(raw, marker)
		if i < 0 {
			continue
		}
		rest := raw[i+len(marker):]
		seg, tail := rest, ""
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			seg, tail = rest[:j], rest[j:]
		}
		if seg != "" {
			return raw[:i+len(marker)] + "***" + tail
		}
		return raw
	}
	return raw
}

// readErrorMessage extracts error_msg/detail from a JSON error body, or the
// trimmed plain text.
func readErrorMessage(r io.Reader) string {
	b, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return ""
	}
	var je struct {
		ErrorMsg string `json:"error_msg"`
		Detail   string `json:"detail"`
		Error    string `json:"error"`
	}
	if json.Unmarshal(b, &je) == nil {
		switch {
		case je.ErrorMsg != "":
			return je.ErrorMsg
		case je.Detail != "":
			return je.Detail
		case je.Error != "":
			return je.Error
		}
	}
	return strings.TrimSpace(string(b))
}

func decodeJSON(resp *http.Response, v any) error {
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// doJSON performs a request and decodes its JSON body into out (when non-nil).
func (c *Client) doJSON(ctx context.Context, method, path string, q url.Values, body io.Reader, contentType string, out any) error {
	req, err := c.newRequest(ctx, method, path, q, body, contentType)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := c.check(resp, req); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	return decodeJSON(resp, out)
}

// postForm sends an application/x-www-form-urlencoded POST.
func (c *Client) postForm(ctx context.Context, path string, q, form url.Values, out any) error {
	return c.doJSON(ctx, http.MethodPost, path, q, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", out)
}

// postJSON sends a JSON body.
func (c *Client) postJSON(ctx context.Context, path string, payload, out any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodPost, path, nil, strings.NewReader(string(b)), "application/json", out)
}

// jsonReader encodes v, panicking only on impossible marshal errors.
func jsonReader(v any) io.Reader {
	b, err := json.Marshal(v)
	if err != nil {
		return strings.NewReader("{}")
	}
	return strings.NewReader(string(b))
}

func isRedirectStatus(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func resolveURL(base, ref string) (string, error) {
	b, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	r, err := url.Parse(ref)
	if err != nil {
		return "", err
	}
	return b.ResolveReference(r).String(), nil
}

// cleanPath normalizes a Seafile file path to start with "/".
func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// cleanDir normalizes a directory path, keeping "/" for the root.
func cleanDir(p string) string {
	p = cleanPath(p)
	if p == "/" {
		return p
	}
	return strings.TrimRight(p, "/")
}

// flexTime decodes a timestamp that may be an epoch number or an ISO string.
type flexTime int64

func (f *flexTime) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if s[0] == '"' {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			*f = 0
			return nil
		}
		*f = flexTime(parseAPITime(str))
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		*f = 0
		return nil
	}
	*f = flexTime(n)
	return nil
}

// flexInt64 decodes an integer that may also arrive as a string or null.
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if s[0] == '"' {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			*f = 0
			return nil
		}
		n, _ := strconv.ParseInt(str, 10, 64)
		*f = flexInt64(n)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		*f = 0
		return nil
	}
	*f = flexInt64(n)
	return nil
}

func parseAPITime(s string) int64 {
	if s == "" {
		return 0
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}
