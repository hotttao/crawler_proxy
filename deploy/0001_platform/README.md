# Media Crawler 工作区接入

先在隔离环境验证 MCP，再增加只读面板。两个声明使用同一个服务 ID，每次提交完整替换目录。样例中的地址和提供者需要替换。所有运行策略默认停用。

| 阶段 | 声明 | 策略 | 开放范围 |
|---|---|---|---|
| 工具 | [service.yaml](service.yaml) | [policy.json](policy.json) | 仅 Agent 发现采集能力 |
| 工具和面板 | [service-panel.yaml](service-panel.yaml) | [policy-panel.json](policy-panel.json) | 另允许面板读取浏览者本人身份、任务、结果和能力 |

面板通过同源会话和 `X-Workspace-ID` 请求 `/_saas/media-crawler/me` 与 `/_saas/media-crawler/catalog`。两个路由分别授权，前者决定显示哪些操作，后者在调用时核权。面板按浏览者授权，工作区共享不会授予另一人的任务访问权。Agent 只可用 `list_crawl_capabilities`。不配置远端 OAuth、个人 Token、账号同步、写入或工作区删除钩子。

## 构建和离线校验

在仓库根目录使用 Node 24、Yarn 1 和 Infra CLI。新环境先执行 `yarn --cwd ui_crawler install --frozen-lockfile`。插件使用独立 Vite 配置和入口，复用宿主 React、ReactDOM、JSX Runtime，不加载独立管理站的代理配置。

```bash
npm --prefix ui_crawler test
npm --prefix ui_crawler run dep-check
npm --prefix ui_crawler run build:plugin
sha256sum deploy/0001_platform/dist/media-crawler.js
infra service apply -f deploy/0001_platform/service.yaml --dry-run
infra service apply -f deploy/0001_platform/service-panel.yaml --dry-run
```

构建脚本检查单文件可执行及注册结果，输出 SHA-256。将只读 JS、对应完整声明、策略、源码提交号、插件版本和摘要一起归档。签核后发布原件，避免发布前重新构建。脚本或元数据有变更时递增插件版本；同一制品重试保留版本。

## 临时平台验收

安装 Go、Docker、OpenSSL、Python 3、Playwright Chromium，准备 Infra 仓库的 `web/dist` 和上面的插件构建产物。运行前确认 Docker 指向本机测试引擎，具备 `postgres:16-alpine`。可通过 `MEDIA_INFRA_DIR` 指定 Infra 工作树。

```bash
MEDIA_INFRA_DIR=/path/to/media_infra python3 -IBu deploy/0001_platform/accept.py
```

脚本复用 Infra 的 `0041_service_publication.py` 测试装配，临时启动独立 PostgreSQL 和回环端口上的平台各进程，构建并启动当前代理。可设 `CRAWLER_PROXY_BIN` 为已审核测试二进制的绝对路径。仅在临时库执行迁移并写合成任务。脚本使用一次性测试身份，验证工具、面板懒加载、共享工作区切换用户、目录补交与停用。退出时关闭进程并移除临时容器。该测试不接触媒体站点，也不验证真实账号授权。

## 发布和回退

1. 在专用环境准备独立数据库、密钥和任务目录，先执行经审核的迁移。通过 [infra.yaml](../../crawler_proxy/conf/infra.yaml) 指定固定签发者和 JWKS 地址。只读阶段保持 `CRAWLER_INFRA_MANAGE=false` 和 `CRAWLER_INFRA_EXECUTE=false`，数据库角色仅授予任务和结果表的查询权限。核对外部 HTTPS 地址与声明、策略一致，管理 API 基址以 `/v1` 结尾。
2. 管理员在发布许可中核准提供者、服务 ID、完整来源及授权修订号。将服务加入 `INTERNAL_SERVICE_IDS`，把对应策略项合并到 `SERVICE_POLICY_FILE`，保留其他服务和既有签发者。保持 `enabled=false`，核对容器内生效的配置。运行策略变更时更新修订号。
3. 受控发布任务注入 `PLATFORM_URL`、限时 `REGISTRATION_TOKEN`，仅安装插件时由管理员另行注入 `PLUGIN_ADMIN_TOKEN`。对审核完成的声明执行上面的 CLI 命令并移除 `--dry-run`。每次按服务串行发布，记录脱敏回执中的 `stage`、`correlation_id`、插件版本和摘要、目录变化，不记录令牌。
4. 从 `/api/mcp-catalog` 回读服务和完整地址。面板阶段额外从 `/api/plugins` 确认启用、版本、唯一面板归属及下载字节摘要。确认后开启对应运行策略并绑定测试工作区。配置键为 `media-crawler`，URL 须完整匹配且未停用。分别复验能力发现、越权拒绝及面板读取。未通过时不扩大开放范围。
5. 若插件上传成功但目录失败，先读回安装和目录状态。匹配已审版本和摘要后执行 `infra service apply -f deploy/0001_platform/service-panel.yaml --spec-only`，仅补交声明。结果未知时同样先核验，避免重复上传。
6. 回退时先关闭运行授权，保留预留项。已签令牌可能继续有效 60 秒，紧急停用同时关闭服务入口。按需禁用插件，提交完整的仅工具声明，核对现存工作区绑定。若恢复旧脚本，先确认后端兼容性，用已留存可信制品和新版本重新发布，刷新已打开页面。复验通过后仅恢复获准能力，保留任务、授权及幂等数据。
