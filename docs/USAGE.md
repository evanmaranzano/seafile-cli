# seafile-cli 命令参考

本文与 `docs/CONTRACT.md` 的命令表逐条对应。示例输出为示意，字段名与 `internal/model` 一致；实际值取决于服务器内容。

## 全局用法

```
seafile-cli [全局 flags] <domain> <method> [参数] [命令 flags]
```

（`auth`、`repo`、`file` 等域是 `domain method` 两级；`search <keyword>` 和 `schema [target]` 按各自语法只有一级或可选参数。）

### 全局 flags

| Flag | 说明 |
|---|---|
| `--server URL` | Seafile 地址，默认取 `SEAFILE_SERVER` 或配置文件 |
| `--token TOKEN` | 访问令牌；写 `--token -` 时从 stdin 读取 |
| `--config PATH` | 指定配置文件，覆盖默认位置 |
| `--json` | 只输出一个 JSON 值（数组或对象），stdout 上不混其他内容 |
| `--jq EXPR` | 用 gojq 表达式处理 JSON，结果逐行打印；隐含 `--json` |
| `--dry-run` | 把每个 HTTP 请求以 `[dry-run] METHOD URL` 打到 stderr，不真正发送，退出 0 |
| `--yes` | 高风险写操作（删除类）的确认门禁 |
| `--verbose` | 把请求日志打到 stderr |
| `-h`, `--help` | 帮助 |

令牌解析顺序：`--token` > 环境变量 `SEAFILE_TOKEN` > 配置文件。服务器地址解析顺序：`--server` > 环境变量 `SEAFILE_SERVER` > 配置文件；没有内置默认地址。
默认配置位置：Windows `%APPDATA%\seafile-cli\config.json`，其他平台 `~/.config/seafile-cli/config.json`，内容 `{"server":"...","token":"..."}`。任何命令都不会打印令牌。

### 安全说明

- 如果服务器只提供 HTTP 明文访问，令牌和文件内容在传输中不加密；不要在不可信网络或公网地址上使用，建议为 Seafile 配置 HTTPS。
- token 保存在本地配置文件，按人分发，不共享账号；配置文件里的 token 只用于保存它的 server，用 `--server` 指向其他地址时须改用 `--token` 或 `SEAFILE_TOKEN`。

`<repo>` 接受资料库名称（模糊、忽略大小写）或 36 位库 ID，内部统一走 `ResolveRepo`。

### 输出与退出码

- 默认：对齐的表格或单行摘要。
- `--json`：一个 JSON 值。
- `--jq`：对 JSON 值执行表达式，每条结果一行。
- 错误写 stderr，格式 `error: <message>`。
- 退出码：`0` 成功；`1` 运行错误；`2` 用法错误，或高风险命令未加 `--yes`。
- 高风险命令未加 `--yes` 时，只打印将要做的事并提示加 `--yes`，以 2 退出，不会发请求。

### 风险等级

| 等级 | 含义 | 命令 |
|---|---|---|
| read | 只读 | 其余全部命令 |
| write | 可回滚的写操作 | `repo create/rename`、`file upload/mkdir/mv/move`、`share create/rm`、`star add/rm`、`trash restore`、`auth login/logout` |
| high | 删除数据，必须 `--yes` | `repo remove`、`file rm`、`trash clean` |

### JSON 结构

| 类型 | 字段 |
|---|---|
| Repo | `id`, `name`, `type`, `owner`, `size`, `modified`, `encrypted`, `permission` |
| Dirent | `type`(`file`/`dir`), `name`, `size`, `mtime`, `id`, `permission` |
| FileMeta | `name`, `size`, `mtime`, `id`, `repo_id`, `path`, `download_url` |
| SearchHit | `repo_id`, `repo_name`, `path`, `name`, `size`, `is_dir`, `mtime` |
| ShareLink | `token`, `link`, `name`, `type`, `path`, `repo_id`, `expire_days`, `has_secret`, `view_count`, `download_count`, `created_at` |
| StarredItem | `repo_id`, `repo_name`, `path`, `is_dir`, `mtime` |
| HistoryEntry | `commit_id`, `rev_file_id`, `mtime`, `size`, `creator_name`, `desc` |
| TrashEntry | `repo_id`, `path`, `name`, `is_dir`, `mtime`, `size`, `deleted_by` |
| Account | `email`, `name`, `usage`, `total`, `institution` |
| Quota | `usage`, `total` |

---

## auth

### `auth login`

保存令牌，或使用用户名密码登录。

```bash
# 令牌从 stdin 读，避免进入 shell 历史
echo "$SEAFILE_TOKEN" | seafile-cli auth login --token -

# 用户名 + 密码（+ 可选 OTP）
seafile-cli auth login --username you@example.com --secret '******' --otp 123456
```

输出示意：

```
logged in as you@example.com
```

### `auth whoami`

```bash
seafile-cli auth whoami
seafile-cli --json auth whoami
```

JSON 示意：

```json
{"email": "you@example.com", "name": "王五", "usage": 1073741824, "total": 10737418240}
```

### `auth logout`

清除本地保存的令牌。

```bash
seafile-cli auth logout
```

输出示意：

```
logged out
```

---

## repo

### `repo list`

```bash
seafile-cli repo list
seafile-cli repo list --type mine     # mine | shared | group
```

JSON 示意：

```json
[{"id": "f1e2...", "name": "My Library", "type": "mine", "size": 1073741824, "modified": 1732000000000}]
```

### `repo info <repo>`

```bash
seafile-cli repo info "My Library"
```

输出示意：

```
My Library  id=f1e2...  owner=you@example.com  size=1.0 GB  modified=2026-12-14 12:00
```

### `repo create <name> [--desc TEXT]`

```bash
seafile-cli repo create 项目归档
seafile-cli repo create 项目归档 --desc "2026 年项目材料"
seafile-cli --json repo create 项目归档
```

输出示意：

```
created repo 项目归档 (id=a1b2...)
```

### `repo rename <repo> <new>`

```bash
seafile-cli repo rename 项目归档 2026-项目归档
```

输出示意：

```
renamed 项目归档 -> 2026-项目归档
```

### `repo remove <repo>`（高风险）

```bash
seafile-cli repo remove 测试库 --yes
```

输出示意：

```
removed repo 测试库
```

未加 `--yes` 时打印将删除的库并以 2 退出。

---

## file

### `file list <repo> [path] [-r]`

```bash
seafile-cli file list "My Library"
seafile-cli file list "My Library" /文档
seafile-cli --json file list "My Library" / -r
```

JSON 示意：

```json
[{"type": "dir", "name": "文档", "size": 0, "mtime": 1732000000000, "id": "abc", "permission": "rw"},
 {"type": "file", "name": "report.pdf", "size": 204800, "mtime": 1732000000000, "id": "def", "permission": "rw"}]
```

### `file stat <repo> <path>`

```bash
seafile-cli --json file stat LibraryA /docs/example.pdf
```

JSON 示意：

```json
{"name": "example.pdf", "size": 48988160, "mtime": 1732000000000,
 "id": "abc", "repo_id": "f1e2...", "path": "/docs/example.pdf"}
```

### `file download <repo> <path> [-o out] [--force]`

```bash
seafile-cli file download LibraryA /docs/example.pdf -o ./example.pdf
seafile-cli file download LibraryA /docs/example.pdf -o ./example.pdf --force
```

输出示意：

```
downloaded /docs/example.pdf -> ./example.pdf (46.7 MB)
```

不给 `-o` 时写到当前目录下与原文件同名的路径。目标文件已存在时默认拒绝，以 2 退出且不发请求；确需覆盖时加 `--force`。

### `file upload <local> <repo> [dir] [--replace]`

```bash
seafile-cli file upload ./report.pdf "My Library" /团队共享
seafile-cli file upload ./report.pdf "My Library" /团队共享 --replace
```

输出示意：

```
uploaded report.pdf -> /团队共享/report.pdf (200.0 KB)
```

同名文件已存在且未加 `--replace` 时，服务端会把新文件改名为 `report (1).pdf` 之类；CLI 按服务端返回的真实文件名输出和回填元数据。

`--replace` 允许覆盖同名文件；不传时不要依赖覆盖行为。

### `file mkdir <repo> <path>`

```bash
seafile-cli file mkdir "My Library" /2026-归档
```

输出示意：

```
created /2026-归档
```

### `file rm <repo> <path> [--dir]`（高风险）

```bash
seafile-cli file rm "My Library" /旧文件.pdf --yes
seafile-cli file rm "My Library" /旧目录 --dir --yes
```

输出示意：

```
removed /旧文件.pdf
removed dir /旧目录
```

### `file mv <repo> <path> <new-name>`

在同一目录内改名：

```bash
seafile-cli file mv "My Library" /report.pdf report-final.pdf
```

输出示意：

```
renamed /report.pdf -> /report-final.pdf
```

### `file move <repo> <path> <dst-dir>`

移动到另一个目录，名称不变：

```bash
seafile-cli file move "My Library" /report.pdf /归档/2026
```

输出示意：

```
moved /report.pdf -> /归档/2026/report.pdf
```

---

## search

### `search <keyword> [--repo <repo>]`

```bash
seafile-cli search 合同
seafile-cli search seafile --repo LibraryA
seafile-cli --jq '.[] | .repo_name + "\t" + .path' search 合同
```

JSON 示意：

```json
[{"repo_id": "f1e2...", "repo_name": "My Library", "path": "/合同/a.pdf",
  "name": "a.pdf", "size": 10240, "is_dir": false, "mtime": 1732000000000}]
```

---

## share

### `share create <repo> <path> [--expire-days N] [--share-code CODE] [--no-download|--upload]`

```bash
seafile-cli share create "My Library" /report.pdf --expire-days 7
seafile-cli share create "My Library" /团队共享 --upload --expire-days 1
seafile-cli --json share create "My Library" /report.pdf
```

`--no-download` 只允许在线查看；`--upload` 允许对方上传（仅目录）。`--share-code` 给链接加访问密码。

JSON 示意：

```json
{"token": "abc123", "link": "https://seafile.example.com/s/abc123/", "name": "report.pdf",
 "type": "file", "path": "/report.pdf", "repo_id": "f1e2...", "expire_days": 7,
 "has_secret": false, "view_count": 0, "download_count": 0, "created_at": "2026-12-14T12:00:00+08:00"}
```

### `share list <repo> [path]`

```bash
seafile-cli --json share list "My Library" /report.pdf
```

输出示意：

```json
[{"token": "abc123", "link": "https://seafile.example.com/s/abc123/", "name": "report.pdf",
  "type": "file", "path": "/report.pdf", "expire_days": 7}]
```

### `share rm <token>`

```bash
seafile-cli share rm abc123
```

输出示意：

```
removed share link abc123
```

### `share open <token>`

查找分享链接并显示链接、token 和是否加密：

```bash
seafile-cli share open abc123
```

输出示意：

```
TOKEN   LINK                          ENCRYPTED
abc123  https://seafile.example.com/s/abc123/  no
```

---

## star

### `star add <repo> <path>`

```bash
seafile-cli star add LibraryA /docs/example.pdf
```

输出示意：

```
starred LibraryA:/docs/example.pdf
```

### `star rm <repo> <path>`

```bash
seafile-cli star rm LibraryA /docs/example.pdf
```

输出示意：

```
unstarred LibraryA:/docs/example.pdf
```

### `star list`

```bash
seafile-cli --json star list
```

JSON 示意：

```json
[{"repo_id": "f1e2...", "repo_name": "LibraryA", "path": "/docs/example.pdf",
  "is_dir": false, "mtime": 1732000000000}]
```

---

## history

### `history list <repo> <path>`

```bash
seafile-cli history list LibraryA /docs/example.pdf
```

JSON 示意：

```json
[{"commit_id": "9f8e...", "rev_file_id": "abc...", "mtime": 1732000000000,
  "size": 48988160, "creator_name": "Alice", "desc": "update example.pdf"}]
```

---

## trash

### `trash list <repo>`

```bash
seafile-cli --json trash list "My Library"
```

JSON 示意（空回收站返回 `[]`）：

```json
[{"repo_id": "f1e2...", "path": "/旧文件.pdf", "name": "旧文件.pdf",
  "is_dir": false, "mtime": 1732000000000, "size": 10240, "deleted_by": "王五"}]
```

### `trash restore <repo> <path>`

```bash
seafile-cli trash restore "My Library" /旧文件.pdf
```

输出示意：

```
restored /旧文件.pdf
```

### `trash clean <repo>`（高风险）

清空整个资料库的回收站，会影响其他成员删除的文件：

```bash
seafile-cli trash clean "My Library" --yes
```

输出示意：

```
cleaned trash for My Library
```

---

## account

### `account info`

```bash
seafile-cli account info
```

JSON 示意：

```json
{"email": "you@example.com", "name": "王五", "usage": 1073741824, "total": 10737418240, "institution": "Example Org"}
```

### `account quota`

```bash
seafile-cli --json account quota
```

JSON 示意：

```json
{"usage": 1073741824, "total": 10737418240}
```

---

## schema

### `schema [domain.method]`

输出命令注册表，方便 agent 自动发现命令和 flags：

```bash
seafile-cli --json schema
seafile-cli --json schema file.rm
```

输出示意：

```json
[{"domain": "file", "name": "rm", "usage": "file rm <repo> <path> [--dir]",
  "risk": "high-risk-write", "flags": [{"name": "dir", "type": "bool"}]}]
```

---

## 组合示例

```bash
# 列出所有库名
seafile-cli --jq '.[].name' repo list

# 找最新一个文件 并下载
seafile-cli --jq '.[0].path' search example.pdf --repo LibraryA \
  | xargs -I{} seafile-cli file download LibraryA {}

# 演练一次删除，只看请求
seafile-cli --dry-run repo remove 测试库

# 分享链接只取 URL
seafile-cli --jq '.link' share create "My Library" /report.pdf --expire-days 7
```

## 真机冒烟测试

```bash
python tests/live_smoke.py --server https://seafile.example.com --repo "My Library" --skip-write   # 只读
python tests/live_smoke.py --server https://seafile.example.com --repo "My Library"               # 只读 + 自测目录内写操作
```

`--server`（或环境变量 `SEAFILE_SERVER`）和 `--repo` 都是必填。只读用例假设：存在名为 `LibraryA` 的资料库且其 `/docs/example.pdf` 可列出、账户至少可见 3 个资料库、`search seafile` 有命中；换环境时请同步调整脚本里的示例夹具。脚本令牌来源：环境变量 `SEAFILE_TOKEN`，否则读取脚本内置的本地配置文件。所有写操作限制在 `/_seafile-cli-selftest_<unix_ts>/`，结束后删除该目录；不会执行 `trash clean`。
