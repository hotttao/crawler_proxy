# Media Crawler 工作区接入

日常发布选择**工具和只读面板**。两个声明共用一个公共服务 ID `media-crawler`，工作区只有一个开关。每次提交完整替换目录，**仅工具版会移除面板和管理 API 地址**，用于预验或回退。两个策略模板初始均停用。

| 用途 | 声明 | 策略 | 开放范围 |
|---|---|---|---|
| 正常发布 | [service-panel.yaml](service-panel.yaml) | [policy-panel.json](policy-panel.json) | Agent 发现采集能力，面板按当前浏览者读取身份、任务、结果和能力 |
| 仅工具 | [service.yaml](service.yaml) | [policy.json](policy.json) | 仅 Agent 发现采集能力 |

Agent 只可用 `list_crawl_capabilities`。共享工作区的 Agent 代表工作区所有者，不能读取个人任务或执行采集。面板通过同源会话和 `X-Workspace-ID` 请求 `/_saas/media-crawler/me` 与 `/_saas/media-crawler/catalog`，分别读取权限和执行获准查询。用户切换后按新的浏览者授权。首版仅面向普通工作区，不配置应用私有 MCP、`identify_caller`、远端 OAuth、账号同步、写入或删除钩子。

## 构建和离线校验

从仓库根目录执行。准备 Python 3.11+、Node 24、Yarn 1，以及从 Infra 仓库根目录用 `go build -o ./infra ./control_plane/cmd/infra` 构建的 CLI。将可信的 `infra` 放入 PATH，或将 `INFRA_CLI` 设为可执行文件的绝对路径。新环境先执行 `yarn --cwd ui_crawler install --frozen-lockfile`。

```bash
npm --prefix ui_crawler test
npm --prefix ui_crawler run dep-check
npm --prefix ui_crawler run build:plugin
python3 -IB -m unittest discover -s deploy/0001_platform -p 'test_*.py'
```

插件采用独立 Vite 入口，复用宿主 React、ReactDOM 和 JSX Runtime。构建检查单文件注册结果并输出 SHA-256。[register.py](register.py) 只读取构建产物。将 `CRAWLER_ORIGIN` 设为已核准的服务来源，不带路径、凭据或查询串。下例使用回环地址，仅供离线验证。

```bash
export CRAWLER_ORIGIN=http://127.0.0.1:8023
export PLATFORM_URL=http://127.0.0.1:18000
python3 -IB deploy/0001_platform/register.py --service-origin "$CRAWLER_ORIGIN"
python3 -IB deploy/0001_platform/register.py --service-origin "$CRAWLER_ORIGIN" \
  --plugin --version 1.0.0 --release-dir ./crawler-1.0.0
(cd ./crawler-1.0.0 && sha256sum -c SHA256SUMS)
```

两条命令都调用 `infra service apply --dry-run`，不联系平台，也不传令牌。第一条只预览工具，无需插件。第二条预览完整声明，成功回执应含 `stage=dry-run` 和 `plugin.state=preview`。省略 `--release-dir` 时自动清理临时文件。指定时只创建新目录，保留 `service.yaml`、`SHA256SUMS` 和面板版的 `dist/media-crawler.js`。声明固定插件 ID `media-crawler-web`、面板 ID `media-crawler`，记录版本和脚本 SHA-256。将通过预检的目录连同源码提交号和审核后的运行策略归档。脚本或插件元数据有变化时使用新版本。

平台和服务使用 HTTPS，本机回环允许 HTTP。服务还可使用下述 Docker 私网 IPv4 地址的 HTTP 8023 端口。拒绝模板里的示例域名。平台来源可用 `--platform-url` 指定，优先于 `PLATFORM_URL`，预览时可省略。只有明确指定 `--apply` 才会使用当前构建发布。若审核和发布分开执行，应按下文直接发布留存原件。

## 本机 Docker 网桥

先按[只读部署](../README.md#infra)准备独立库并启动后端，保持 `127.0.0.1:8023`、`CRAWLER_INFRA_MANAGE=false` 和 `CRAWLER_INFRA_EXECUTE=false`。容器内的回环地址指向容器自身。按[网桥操作说明](LOCAL.md)确认实际网关，使用 [local.py](local.py) 预览和转发。本机平台固定为 `http://127.0.0.1:18000`，网桥只转发 `POST /mcp`、`GET /v1/me` 和 `POST /v1/catalog`。

## 临时平台验收

安装 Go、Docker、OpenSSL、Python 3、Playwright Chromium，准备 Infra 仓库的 `web/dist` 和上面的插件构建产物。运行前确认 Docker 指向本机测试引擎，具备 `postgres:16-alpine`。可通过 `MEDIA_INFRA_DIR` 指定 Infra 工作树。

```bash
MEDIA_INFRA_DIR=/path/to/media_infra python3 -IBu deploy/0001_platform/accept.py
```

脚本复用 Infra 的 `0041_service_publication.py` 测试装配，临时启动独立 PostgreSQL 和回环端口上的平台进程，构建并启动当前代理。可设 `CRAWLER_PROXY_BIN` 为已审核测试二进制的绝对路径。仅在临时库迁移并写合成任务。一次性测试身份验证工具、面板懒加载、共享工作区切换用户、目录补交与停用。退出时关闭进程并移除临时容器。该测试不接触媒体站点，也不验证真实账号授权。

## 发布和回退

1. **预留并停用。** 按[只读部署](../README.md#infra)配置独立数据库、固定签发者与 JWKS。管理员在 `PUBLICATION_GRANTS_FILE` 追加 `crawler-provider`、`media-crawler`、实际来源及授权修订号。向 `INTERNAL_SERVICE_IDS` 追加 `media-crawler`，把对应策略中的服务项合并到 `SERVICE_POLICY_FILE`，保留其他服务和既有签发者。替换样例来源，核对 `/mcp` 和 `/v1`，保持 `enabled=false`，检查容器内生效的配置。运行策略变更时更新修订号。内部发现应返回 `oauth_required=false`。
2. **按服务串行发布。** 审核实际目标、完整声明和脚本。受控任务注入目标 `PLATFORM_URL` 与限时 `REGISTRATION_TOKEN`，仅安装时由管理员另行注入 `PLUGIN_ADMIN_TOKEN`。把 `RELEASE_DIR` 设为该目标的已审目录，核对摘要后发布原件。保留回执中的 `stage`、`correlation_id`、插件版本、摘要和目录变化，不记录令牌。

   ```bash
   (cd "${RELEASE_DIR:?}" && sha256sum -c SHA256SUMS && "${INFRA_CLI:-infra}" service apply -f service.yaml)
   ```

3. **回读后启用。** 从 `/api/mcp-catalog` 核对服务、说明与完整地址。从 `/api/plugins` 核对已启用版本、唯一面板归属和下载字节摘要。确认后开启策略，仅绑定一个普通工作区，配置键为 `media-crawler`，URL 须完整匹配且未停用。确认 Agent 提示词中说明仅出现一次，工具仅有能力查询。未启用执行器时允许 `ready=false` 和空列表。验证面板本人读取、跨用户拒绝、关闭绑定或撤权后重载配置时说明消失，确认已有 Workflow 仍可用。
4. **只补交目录。** 若上传成功但目录失败，或结果未知，先读回安装和目录状态。确认版本及摘要符合审核记录后，只传注册令牌，对上面的原件发布命令追加 `--spec-only`。使用 `register.py` 时须同时保留 `--plugin --version` 和原构建，实际补交加 `--apply --spec-only`。不要盲目重传或自动删除插件。
5. **回退。** 先停用运行策略并解除新绑定，保留内部服务预留项。已签令牌可能继续有效 60 秒，紧急停用同时关闭服务入口。仅回退面板时，按需禁用插件，提交已审核的仅工具版并切换到相应策略。若恢复旧脚本，确认后端兼容后用留存可信制品和新版本重新发布。刷新已打开页面，复验后仅恢复获准能力，保留任务、授权及幂等数据。
