# Security Policy

## 报告漏洞

请通过 [GitHub Security Advisory](https://github.com/evanmaranzano/seafile-cli/security/advisories/new) 私下报告安全问题。如果该入口不可用，可以开一个不含敏感信息的 issue，说明大致影响范围，由维护者转入私下沟通。

报告时请不要包含：

- 真实令牌、密码或 OTP；
- 真实服务器地址、内网 IP 或组织名称；
- 文件内容或分享链接。

可以附上脱敏后的命令、错误信息和最小复现步骤。维护者会在确认后协调修复与披露时间。

## 支持范围

- 最新 release 与 `main` 分支接受安全修复。
- 更早的版本不保证单独回补；升级到最新版本是首选处置方式。
- 本仓库只包含命令行客户端。Seafile 服务端本身的漏洞请报告给 [Seafile 官方](https://www.seafile.com/en/security/)。

## 令牌处理

- 令牌来源优先级：`--token` > `SEAFILE_TOKEN` > 配置文件。`--token -` 从 stdin 读取，避免进入 shell 历史或进程参数。
- CLI 不会把令牌打印到 stdout/stderr，也不会写入日志。
- 配置文件中的令牌只用于保存它的 server。`--server` 指向其他地址时，必须显式提供 `--token` 或 `SEAFILE_TOKEN`，防止令牌被发送到非预期主机。
- 配置文件以用户私有权限保存（类 Unix 下为 `0600`）。请把配置文件视为凭据，不要提交到版本库。
- 如果服务器只提供 HTTP 明文，令牌和文件内容在传输中不受保护；请使用 HTTPS，或仅在可信网络内使用。
