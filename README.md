# seafile-cli

面向 agent 和脚本的自托管 [Seafile](https://www.seafile.com/) 命令行客户端：一个 Go 单文件二进制，按 `domain method` 组织命令，用 `--json` / `--jq` 输出可程序化处理的结果。

A JSON-first command-line client for self-hosted Seafile, built for agents and scripts. One static binary, no runtime dependencies.

## 特性

- **资料库**：`repo list / info / create / rename / remove`
- **文件**：`file list / stat / download / upload / mkdir / rm / mv / move`，支持递归列目录
- **搜索**：`search`，跨库搜索，社区版自动回退到逐库搜索
- **分享链接**：`share create / list / rm / open`，支持有效期、访问密码和上传权限
- **版本与回收站**：`history list`、`trash list / restore / clean`
- **收藏与账户**：`star add / rm / list`、`account info / quota`
- **认证**：`auth login / whoami / logout`，令牌可来自 flag、环境变量或配置文件
- **版本**：`--version` 与 `version` 输出构建版本和 commit
- **agent skill**：`skill install` 把内置的 `SKILL.md` 安装到 agent 技能目录，一条命令接入
- **机器可读**：`--json` 输出单个 JSON 值；`--jq` 直接执行 gojq 表达式
- **安全默认值**：命令自带风险分级，删除类操作不加 `--yes` 不会发请求；`--dry-run` 只打印请求
- **agent 可发现**：`schema` 输出完整的命令注册表，包含 flags 和风险等级

## 与官方 seaf-cli / rclone 的区别

| 工具 | 定位 |
|---|---|
| 官方 `seaf-cli` | 面向资料库同步（clone / sync），不做细粒度的单文件操作，也没有 JSON 输出约定 |
| `rclone` | 通用云存储同步，Seafile 只是众后端之一；命令模型偏向文件系统复制 |
| `seafile-cli` | 直接调用 Seafile Web API v2.1，按 Seafile 的概念（资料库、分享链接、回收站、版本历史）建模，输出面向程序解析，适合 agent 编排 |

它不是同步工具，不维护本地副本；每次命令都对应一次或多次明确的 API 调用。

## 与 lark-cli 的关系

两者只是命令"形状"相同，代码上互不依赖：都按 `domain method` 组织命令（`repo list`、`file download`），都提供 `--json`、`--jq`、`--dry-run`、`--yes` 风险门禁和统一的退出码。lark-cli 操作飞书，seafile-cli 操作 Seafile；agent 学会其中一个的用法，另一个可以直接迁移。

## 安装

### 1. Release 二进制

从 [GitHub Releases](https://github.com/evanmaranzano/seafile-cli/releases) 下载对应平台的压缩包，解压后把可执行文件放进 `PATH`。

### 2. `go install`

需要 Go 1.24+：

```bash
go install github.com/evanmaranzano/seafile-cli@latest
```

安装出的命令名是 `seafile-cli`，产物在 `$(go env GOPATH)/bin/seafile-cli`（Windows 下为 `%USERPROFILE%\go\bin\seafile-cli.exe`）。

```bash
go build -trimpath -ldflags "-s -w -X main.version=$(git describe --tags --always)" -o seafile-cli .
```

Windows 下可用仓库自带的脚本：

```pwsh
pwsh -NoProfile -File scripts/build.ps1 -Version 0.1.0
```

### 3. npm / npx（一行）

直接从 GitHub 运行，无需先发布到 npm：

```bash
npx github:evanmaranzano/seafile-cli --help
npx github:evanmaranzano/seafile-cli skill install
```

npm registry 上架后可以换成短名字（当前尚未发布）：

```bash
npx seafile-cli@latest --help
```

包装包会下载与当前平台匹配的 release 二进制、校验 SHA256 并缓存，不需要本地安装 Go。

### 4. Agent skill（一行）

```bash
seafile-cli skill install
# 或未安装 CLI 时
npx github:evanmaranzano/seafile-cli skill install
```

默认写入 `~/.claude/skills/seafile-cli/SKILL.md`（`~/.claude` 不存在时退到 `~/.config/seafile-cli/skills`）。`--dir PATH` 指定其他技能根目录，`--force` 覆盖已有文件，`--print` 只输出内容不落盘。Claude Code、Codex、Orca 等读取技能目录的 agent 都能直接用。

### 代理（Behind a proxy）

npm 包装包下载 release 资产时读取标准代理环境变量（node 的 `https` 模块本身不读这些变量，包装包自己实现）：

- `HTTPS_PROXY` / `https_proxy`：https 下载使用，通过 HTTP `CONNECT` 隧道；
- `HTTP_PROXY` / `http_proxy`：http 下载使用；
- `ALL_PROXY` / `all_proxy`：上面两项都未设置时的回退；
- `NO_PROXY` / `no_proxy`：逗号分隔的直连列表，支持 `*`、域名后缀（`example.com`、`.example.com`、`*.example.com`）和 `host:port` 精确匹配。

代理 URL 可以带凭据，包装包会转成 `Proxy-Authorization: Basic`；重定向后的 URL 也会重新走同一套代理与 `NO_PROXY` 判断。只支持 `http://` 的代理端点（不支持 socks）。

Windows PowerShell：

```powershell
$env:HTTPS_PROXY = "http://user:pass@proxy.example.com:8080"
$env:NO_PROXY = "localhost,127.0.0.1,.internal.example.com,git.example.com:8443"
npx github:evanmaranzano/seafile-cli --version
```

bash / zsh：

```bash
export HTTPS_PROXY="http://user:pass@proxy.example.com:8080"
export NO_PROXY="localhost,127.0.0.1,.internal.example.com"
npx github:evanmaranzano/seafile-cli --version
```

如果代理也到不了 GitHub，可以把资产放到自建镜像，再让包装包从镜像下载（目录下需要有本平台的压缩包和 `checksums.txt`）：

```powershell
$env:SEAFILE_CLI_DOWNLOAD_BASE = "https://mirror.example.com/seafile-cli/v0.1.0/"
npx github:evanmaranzano/seafile-cli --version
```

下载超时是 300 秒；失败信息会提示检查 `HTTPS_PROXY` 或改用 `SEAFILE_CLI_DOWNLOAD_BASE`。

## 快速开始

Seafile 服务器地址通过 `--server` 或环境变量 `SEAFILE_SERVER` 提供，下文以 `https://seafile.example.com` 为例。

```bash
export SEAFILE_SERVER=https://seafile.example.com

# 1) 登录：从 stdin 读取令牌，避免进入 shell 历史
read -rs SEAFILE_TOKEN && export SEAFILE_TOKEN
printf '%s' "$SEAFILE_TOKEN" | seafile-cli auth login --token -

# 2) 列出资料库
seafile-cli repo list

# 3) 下载文件
seafile-cli file download "My Library" /docs/example.pdf -o ./example.pdf

# 4) 搜索
seafile-cli search report --repo "My Library"

# 5) 创建分享链接（7 天有效）
seafile-cli share create "My Library" /docs/example.pdf --expire-days 7
```

`<repo>` 可以写资料库名称（模糊匹配、忽略大小写）或 36 位库 ID。

## 全局 flags

| Flag | 说明 |
|---|---|
| `--server URL` | Seafile 地址，默认取 `SEAFILE_SERVER` 或配置文件 |
| `--token TOKEN` | 访问令牌；写 `--token -` 时从 stdin 读取 |
| `--config PATH` | 指定配置文件，覆盖默认位置 |
| `--json` | 只输出一个 JSON 值，stdout 不混其他内容 |
| `--jq EXPR` | 用 gojq 表达式处理 JSON，结果逐行打印；隐含 `--json` |
| `--dry-run` | 把每个 HTTP 请求以 `[dry-run] METHOD URL` 打到 stderr，不真正发送 |
| `--yes` | 高风险写操作（删除类）的确认门禁 |
| `--verbose` | 把请求日志打到 stderr |
| `--version` | 输出 `seafile-cli <version> (<commit>)` 后退出 |

退出码：`0` 成功；`1` 运行错误；`2` 用法错误，或高风险命令缺少 `--yes`。

`--dry-run`、`--yes` 和 `--json` 可以组合使用。例如先演练再执行：

```bash
seafile-cli --dry-run repo remove "My Library"   # 只打印请求，退出 0
seafile-cli repo remove "My Library" --yes       # 真正删除
```

## 配置与令牌

令牌解析顺序：`--token` > `SEAFILE_TOKEN` > 配置文件。

配置文件位置：

- Windows：`%APPDATA%\seafile-cli\config.json`
- 其他平台：`~/.config/seafile-cli/config.json`

内容为 `{"server":"...","token":"..."}`。CLI 不会把令牌打印到任何输出。

## 安全注意

- **HTTP 明文**：如果服务器只提供 `http://`，令牌和文件内容在传输中不加密。请优先使用 HTTPS，或仅在可信网络内使用。
- **令牌按人分发**：不要共享账号或令牌；脚本和 CI 使用环境变量，交互式登录使用 `auth login --token -` 从 stdin 输入。
- **配置令牌绑定服务器**：配置文件里的令牌只用于保存它的那个 server。用 `--server` 指向其他地址时，必须改用 `--token` 或 `SEAFILE_TOKEN`，避免令牌被带到非预期主机。
- **删除类命令**：`repo remove`、`file rm`、`trash clean` 属于高风险操作，必须显式加 `--yes`；`trash clean` 会清空整个资料库的回收站，影响其他成员。
- **分享链接**：链接本身即访问凭据，按需设置有效期和访问密码，不要发到不可信渠道。

## 兼容性

- 目标兼容 Seafile 6.x – 13.x 的 Web API v2.1；真机验证在 Seafile 13.x 社区版完成，其他小版本按同一套接口实现，未逐版本实测。
- 社区版（CE）可能拒绝跨库搜索接口（返回 403），此时 `search` 自动回退为逐库搜索并合并结果；回退有上限（最多 200 个资料库、500 条结果），避免一次搜索变成无界扇出。
- 不同 Seafile 版本的返回字段可能略有差异，CLI 对缺失字段按零值处理；以当前服务器实际返回为准。

## 开发与测试

```bash
go test ./... -count=1
npm test                       # npm 启动器的平台/下载/校验/代理测试
python -m py_compile tests/live_smoke.py
pwsh -NoProfile -File scripts/release.ps1 -Version 0.1.0   # 6 平台产物 + checksums
```

`tests/live_smoke.py` 是可选的真机冒烟测试，必须显式提供 `--server` 或 `SEAFILE_SERVER`，以及 `--repo`；写操作只发生在 `/_seafile-cli-selftest_<unix_ts>/` 目录内。只读用例假设存在名为 `LibraryA` 的资料库（`/docs/example.pdf` 可列出）、至少 3 个资料库，且 `search seafile` 有命中；换环境时请调整脚本中的示例夹具。

## License

[MIT](LICENSE) © 2026 evanmaranzano
