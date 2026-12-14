// Package model holds the shared data shapes for seafile-cli.
// Every command renders these; every client method returns these.
package model

// Repo is a Seafile library (repo).
type Repo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Owner      string `json:"owner"`
	Size       int64  `json:"size"`
	Modified   int64  `json:"modified"`
	Encrypted  bool   `json:"encrypted"`
	Permission string `json:"permission"`
}

// Dirent is one entry in a directory listing.
type Dirent struct {
	Type       string `json:"type"` // file | dir
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	MTime      int64  `json:"mtime"`
	ID         string `json:"id"`
	Permission string `json:"permission"`
}

// FileMeta is a single file's metadata.
type FileMeta struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	MTime    int64  `json:"mtime"`
	ID       string `json:"id"`
	RepoID   string `json:"repo_id"`
	Path     string `json:"path"`
	Download string `json:"download_url,omitempty"`
}

// SearchHit is one file search result.
type SearchHit struct {
	RepoID string `json:"repo_id"`
	Repo   string `json:"repo_name"`
	Path   string `json:"path"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	IsDir  bool   `json:"is_dir"`
	MTime  int64  `json:"mtime"`
}

// ShareLink is a file or folder share link.
type ShareLink struct {
	Token       string `json:"token"`
	Link        string `json:"link"`
	Name        string `json:"name"`
	Type        string `json:"type"` // file | dir
	Path        string `json:"path"`
	RepoID      string `json:"repo_id"`
	ExpireDays  int    `json:"expire_days"`
	HasPassword bool   `json:"has_secret"`
	ViewCnt     int    `json:"view_count"`
	DownloadCnt int    `json:"download_count"`
	CreatedAt   string `json:"created_at"`
}

// StarredItem is one starred file or folder.
type StarredItem struct {
	RepoID string `json:"repo_id"`
	Repo   string `json:"repo_name"`
	Path   string `json:"path"`
	IsDir  bool   `json:"is_dir"`
	MTime  int64  `json:"mtime"`
}

// HistoryEntry is one revision of a file.
type HistoryEntry struct {
	CommitID  string `json:"commit_id"`
	RevFileID string `json:"rev_file_id"`
	MTime     int64  `json:"mtime"`
	Size      int64  `json:"size"`
	Creator   string `json:"creator_name"`
	Desc      string `json:"desc"`
}

// TrashEntry is one item in a repo's trash.
type TrashEntry struct {
	RepoID    string `json:"repo_id"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	IsDir     bool   `json:"is_dir"`
	MTime     int64  `json:"mtime"`
	Size      int64  `json:"size"`
	DeletedBy string `json:"deleted_by,omitempty"`
}

// Account is the signed-in user.
type Account struct {
	Email       string `json:"email"`
	Name        string `json:"name"`
	Usage       int64  `json:"usage"`
	Total       int64  `json:"total"`
	Institution string `json:"institution,omitempty"`
}

// Quota is a user's storage quota.
type Quota struct {
	Usage int64 `json:"usage"`
	Total int64 `json:"total"`
}
