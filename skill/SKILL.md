---
name: seafile-cli
description: 操作自托管 Seafile 云盘的命令行工具。当用户要查找 Seafile 里的文件、列出资料库/目录、下载或上传文件、查看版本历史、发分享链接、看回收站或配额时使用。触发词：Seafile、云盘、资料库、分享链接、文件历史、回收站、上传/下载文件。
---

# seafile-cli

用 `seafile-cli` 操作自托管 Seafile。命令形状是 `domain method`，支持 `--json` / `--jq` / `--dry-run`，适合 agent 直接解析。

## 安装

从 [GitHub Releases](https://github.com/evanmaranzano/seafile-cli/releases) 下载二进制并放进 `PATH`；或从源码构建（需要 Go 1.24+）：

```bash
git clone https://github.com/evanmaranzano/seafile-cli.git
cd seafile-cli
go build -o seafile-cli .
```

下文用变量 `$SEAFILE` 代指可执行文件的路径：

```pwsh
$SEAFILE = "seafile-cli"   # 或可执行文件的绝对路径
```

## 认证

令牌来源优先级：`--token` > `SEAFILE_TOKEN` > `%APPDATA%\seafile-cli\config.json`。

```pwsh
$env:SEAFILE_TOKEN = "<用户的令牌>"
$env:SEAFILE_SERVER = "https://seafile.example.com"
& $SEAFILE auth whoami
```

需要持久登录时让用户自己执行 `auth login --token -` 从 stdin 输入，不要替用户索要或转写令牌。服务器地址由 `--server` 或 `SEAFILE_SERVER` 提供，没有内置默认值。

## 命令速查

| 目的 | 命令 |
|---|---|
| 确认身份 | `& $SEAFILE auth whoami` |
| 登录/退出 | `& $SEAFILE auth login --token -`、`& $SEAFILE auth logout` |
| 列出资料库 | `& $SEAFILE --json repo list` |
| 按类型列库 | `& $SEAFILE repo list --type shared` |
| 库信息 | `& $SEAFILE repo info "My Library"` |
| 新建/改名/删除库 | `& $SEAFILE repo create 新库`、`repo rename 旧 新`、`repo remove 库 --yes` |
| 查看目录 | `& $SEAFILE --json file list "My Library" /文档` |
| 递归目录 | `& $SEAFILE --json file list "My Library" / -r` |
| 文件元数据 | `& $SEAFILE --json file stat LibraryA /docs/example.pdf` |
| 下载 | `& $SEAFILE file download LibraryA /docs/example.pdf -o .\example.pdf`（本地已存在时加 `--force`） |
| 上传 | `& $SEAFILE file upload .\a.pdf "My Library" /目录` |
| 覆盖上传 | `& $SEAFILE file upload .\a.pdf "My Library" /目录 --replace` |
| 建目录 | `& $SEAFILE file mkdir "My Library" /新目录` |
| 改名 | `& $SEAFILE file mv "My Library" /a.pdf b.pdf` |
| 移动 | `& $SEAFILE file move "My Library" /a.pdf /归档` |
| 删除文件 | `& $SEAFILE file rm "My Library" /a.pdf --yes` |
| 删除目录 | `& $SEAFILE file rm "My Library" /旧目录 --dir --yes` |
| 搜索 | `& $SEAFILE --json search 合同 --repo "My Library"` |
| 发分享链接 | `& $SEAFILE --json share create "My Library" /a.pdf --expire-days 7` |
| 列出分享 | `& $SEAFILE --json share list "My Library" /` |
| 取消分享 | `& $SEAFILE share rm <share-token>` |
| 打开分享 | `& $SEAFILE share open <share-token>` |
| 收藏/取消 | `& $SEAFILE star add <repo> <path>`、`& $SEAFILE star rm <repo> <path>` |
| 收藏列表 | `& $SEAFILE --json star list` |
| 版本历史 | `& $SEAFILE --json history list <repo> <path>` |
| 回收站 | `& $SEAFILE --json trash list "My Library"` |
| 恢复 | `& $SEAFILE trash restore "My Library" /a.pdf` |
| 清空回收站 | `& $SEAFILE trash clean "My Library" --yes` |
| 账户信息 | `& $SEAFILE --json account info` |
| 配额 | `& $SEAFILE --json account quota` |
| 命令表 | `& $SEAFILE --json schema` |

输出选择：加 `--json` 取结构化结果；`--jq '.[].name'` 直接取字段；操作前不确定请求时加 `--dry-run`。

## 退出码

- `0` 成功。
- `1` 运行错误，stderr 为 `error: <message>`。
- `2` 用法错误，或高风险命令没有 `--yes`。

## 安全红线

1. 默认只读：先 `repo list` / `file list` / `search`，确认目标后再写。
2. 删除类命令（`repo remove`、`file rm`、`trash clean`）必须先向用户确认，并且只对用户点名的对象执行；`trash clean` 会清掉全库回收站，影响其他人。
3. 写操作优先落在新建目录，不要覆盖用户既有文件；覆盖上传必须显式使用 `--replace` 并确认。
4. 不打印、不回显、不写入任何令牌；不要把 `--token` 的值放进命令行、日志或回复。
5. 分享链接只创建用户要求的那一个，用完按用户要求删除；不要把链接发到外部渠道。
6. 真机冒烟测试用 `tests/live_smoke.py`，写用例只在 `/_seafile-cli-selftest_<ts>/` 内，不要手工扩大范围。
