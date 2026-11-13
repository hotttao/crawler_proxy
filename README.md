# media-harness

媒体采集工程的父仓库。Go/Hertz proxy 在本仓库开发，采用 `harness/contributing/` 的规范，通过明确的 HTTP 协议接入 media_agent。默认本地部署无需 media_agent 登录；新 proxy 验收切换后替代旧 media_crawler。

## 获取与初始化

```bash
git clone --branch proxy git@gitee.com:media-ai/media-harness.git
cd media-harness
./deploy/init.sh
```

所有已有子仓库由 `.gitmodules` 登记，父仓库只保存它们的提交引用。需要具备对应 Gitee 仓库的 SSH 访问权限。

| 命令 | 行为 |
| --- | --- |
| `./deploy/init.sh init` | 初始化子模块，恢复父仓库记录的提交；默认命令 |
| `./deploy/init.sh pull` | 当前父分支快进拉取，再恢复对应子模块提交 |
| `./deploy/init.sh push` | 推送子模块当前分支已有提交，然后检查子模块提交已推送并推送父分支 |
| `./deploy/init.sh status` | 显示父仓库与子模块状态 |

脚本不自动 commit，不强推、不自动 stash。`pull` 不把子模块升级到远端最新版本；升级须在对应子模块中显式进行并提交父仓库引用。遇到错误停止，前面成功的仓库操作不会自动回滚。

## 修改与提交

父仓库在 `proxy` 分支开发。修改某个子模块代码前，在该子模块执行 `git checkout -b proxy`；分支已存在时用 `git checkout proxy`。初始化后的子模块通常处于 detached HEAD，这是固定版本的正常状态。

先在子模块提交变更，再在父仓库 `git add <子模块目录>` 并提交新引用，最后运行 `./deploy/init.sh push`。未提交变更不会被推送；只有已经初始化的子模块会执行分支推送，父仓库仍会检查其记录的提交是否已发布。

## 设计

- [设计 review](docs/review/crawler-proxy-design.md)
- [领域设计](docs/ddd/CONTEXT-MAP.md)
- [spec](docs/spec/crawler-proxy.md)
- [实施计划](docs/plan/crawler-proxy.md)

`harness/` 当前包含从原工程带来的规范和工具；其中部分工具依赖原 media_agent 的目录结构，不能将其存在视为已完成本仓库适配。

## 开发检查

工具版本及安装方式见 [harness/README.md](harness/README.md)。在仓库根运行 `make generate` 生成配置与 API，`make generation-check` 验证重复生成，`make check` 检查 workspace 的公共模块及所有服务。启动：`cd crawler_proxy && go run .`。

## 命令行

[crawler-cli](crawler-cli/README.md) 通过 IDL 生成的 Hertz client 操作健康、身份、凭据、采集任务及结果。仓库根运行 `go run ./crawler-cli --help`；模块已纳入统一 `make check`。
