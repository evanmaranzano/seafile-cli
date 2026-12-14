# seafile-cli contract (frozen before fan-out)

Goal: a Go single-binary CLI over a self-hosted Seafile at https://seafile.example.com, shaped like lark-cli (domain, resource, method; schema; --json; --jq; --dry-run; risk levels). Built for agents first, usable by technical staff.

Module: `github.com/evanmaranzano/seafile-cli`.

## File ownership (do not edit files you do not own)

| Owner | Files |
|---|---|
| core (A) | `internal/api/*.go` except `api.go` |
| cli-core (B) | `cmd/root.go`, `cmd/auth.go`, `cmd/repo.go`, `cmd/file.go`, `main.go` |
| cli-domains (C) | `cmd/search.go`, `cmd/share.go`, `cmd/star.go`, `cmd/history.go`, `cmd/trash.go`, `cmd/account.go` |
| docs-tests (D) | `tests/*`, `README.md`, `docs/USAGE.md`, `skill/SKILL.md`, `scripts/*` |
| integration (E) | anything, but only to fix build/test failures |
| Frozen (contract) | `go.mod`, `internal/model/model.go`, `internal/api/api.go`, `cmd/contract.go`, `internal/cli/cli.go`, this file |

Adding an interface method or model field requires the integrator, not a slice owner.

## Command surface

Global flags: `--server URL`, `--token TOKEN` (or `--token -` to read stdin), `--config PATH`, `--json`, `--jq EXPR`, `--dry-run`, `--yes`, `--verbose`, `-h/--help`.

| Domain | Methods |
|---|---|
| auth | `login` (token via flag/stdin, or `--username` + `--secret` + `--otp`), `whoami`, `logout` |
| repo | `list [--type mine\|shared\|group]`, `info <repo>`, `create <name>`, `rename <repo> <new>`, `remove <repo>` (high) |
| file | `list <repo> [path] [-r]`, `stat <repo> <path>`, `download <repo> <path> [-o out]`, `upload <local> <repo> [dir] [--replace]`, `mkdir <repo> <path>`, `rm <repo> <path> [--dir]` (high), `mv <repo> <path> <new-name>`, `move <repo> <path> <dst-dir>` |
| search | `search <keyword> [--repo <repo>]` |
| share | `create <repo> <path> [--expire-days N] [--share-code CODE] [--no-download\|--upload]`, `list <repo> [path]`, `rm <token>`, `open <token>` |
| star | `add <repo> <path>`, `rm <repo> <path>`, `list` |
| history | `list <repo> <path>` |
| trash | `list <repo>`, `restore <repo> <path>`, `clean <repo>` (high) |
| account | `info`, `quota` |
| schema | `schema [domain.method]` |

`<repo>` accepts a library name (fuzzy, case-insensitive) or its 36-char ID; resolve through `ResolveRepo`.

## Output contract

- Default: human table or one-line summaries on stdout.
- `--json`: a single JSON value (array or object) built from the model structs, nothing else on stdout.
- `--jq EXPR`: apply gojq to the JSON value and print results, one per line when several. --jq implies JSON mode.
- Errors go to stderr as `error: <message>`; exit 1. Usage errors exit 2.
- `--dry-run`: every HTTP request is printed as `[dry-run] METHOD URL` to stderr, no request is sent, command exits 0.
- A high-risk command without `--yes` prints what it would do, says to pass --yes, exits 2.

## Auth and config

Resolution order: flags > env `SEAFILE_SERVER` / `SEAFILE_TOKEN` > config file.
Config path: `%APPDATA%\seafile-cli\config.json` on Windows, `~/.config/seafile-cli/config.json` elsewhere. Contents `{"server":"...","token":"..."}`. Never print the token.

## Endpoints (verify each against seahub source before coding)

Check `https://raw.githubusercontent.com/haiwen/seahub/master/seahub/urls.py` and the module under `seahub/api2/endpoints/` (curl works). Known:

- `GET /api2/auth/ping/`
- `GET /api2/account/info/`, `GET /api/v2.1/accounts/{email}/quota/`
- `GET /api2/repos/`, `GET /api2/repos/{id}/`, `POST /api2/repos/`, `POST /api2/repos/{id}/?op=rename`, `DELETE /api2/repos/{id}/`
- `GET /api2/repos/{id}/dir/?p=&t=&recursive=`, `POST /api2/repos/{id}/dir/?p=` (`operation=mkdir`), `DELETE /api2/repos/{id}/dir/?p=`
- `GET /api2/repos/{id}/file/?p=`, `GET /api2/repos/{id}/file/?p=&dl=1`
- `GET /api2/repos/{id}/upload-link/?p=` then multipart POST (`parent_dir`, `relative_path`, `replace`, `file`)
- file ops: `POST /api2/repos/{id}/file/?p=` ops (`rename`, `move`), `DELETE /api2/repos/{id}/file/?p=`
- `GET /api/v2.1/search-file/?repo_id=&q=`
- `GET|POST /api/v2.1/share-links/`, `GET|DELETE /api/v2.1/share-links/{token}/`
- `GET|POST /api/v2.1/starred-items/`, `DELETE /api/v2.1/starred-items/?repo_id=&path=`
- `GET /api/v2.1/repos/{id}/file/history/?p=`
- `GET /api/v2.1/repos/{id}/trash/`, `POST /api/v2.1/repos/{id}/trash/` (restore), `DELETE /api/v2.1/repos/{id}/trash/` (clean)

When an endpoint differs from the list, follow the source and note it in your report.

## Safety rules for live testing

- Reads: any library is fine.
- Writes: only inside a fresh folder `/_seafile-cli-selftest_<unix-ts>/` in `My Library`. Delete it at the end. Never touch existing files.
- Share-link tests: create, list, resolve, delete the link you created.
- Never print or commit the token. Live scripts read `SEAFILE_TOKEN` or their built-in fallback config internally.
- `git commit` only by the integration agent.

## internal/cli helpers (cli-core writes these, every command calls them)

```go
package cli

func PrintJSON(w io.Writer, v any) error
func ApplyJQ(expr string, v any, w io.Writer) error   // gojq, prints each result
func Emit(w io.Writer, jsonMode bool, jq string, v any, headers []string, rows [][]string) error
func Table(w io.Writer, headers []string, rows [][]string)
func Bytes(n int64) string   // "1.2 MB"
func Time(ms int64) string   // local "2006-01-02 15:04"
func Confirm(prompt string) bool // reads stdin "y"
```

Emit: when jq is set, marshal v and run ApplyJQ; when jsonMode, PrintJSON; else Table. A command builds only its rows and passes its typed result as v.

## Coding rules

- Go stdlib plus `github.com/itchyny/gojq` only.
- Every exported method has a test that uses `httptest` (client) or a fake `api.API` (commands).
- `go vet ./...`, `gofmt`, `go test ./...` clean before you report PASS.
