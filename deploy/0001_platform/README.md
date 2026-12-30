# Media Crawler 接入 ServiceSpec v2

使用一个公共目录项 `media-crawler`。发布者准备一份完整声明，使用 Infra 的通用 CLI 或 [Go SDK](../../../../github/media_infra/pkg/server-sdk/service.go) 预览、提交、查询或撤回。运行时不需要发布密钥。平台侧遵循 [ServiceSpec 接入标准](../../../../github/media_infra/docs/interface/service_spec.md)。

| 入口 | 代表谁 | 本次开放范围 |
|---|---|---|
| Agent MCP | 工作区所有者 | 仅 `list_crawl_capabilities`，用于发现能力。`ready=false` 是执行器关闭时的正常结果 |
| Infra Web 面板 | 当前浏览者 | 身份和功能提示、公开能力、本人任务、详情及结果 |
| 可选 CookieBridge | 已配对用户及该浏览器 | 站点授权状态与指定回执，不能上传 Cookie、确认授权或启动采集 |

## 1. 核对目标

- **部署方**按[只读部署](../README.md#infra)配置固定签发者、JWKS 和独立数据库。服务应提供 `POST /mcp`、`GET /v1/me`、`POST /v1/catalog`。本机容器通过[回环服务与 Docker 网桥](LOCAL.md)访问。不要把用户登录凭据或发布密钥传给面板。
- **管理员**在平台管理后台的「服务」中核对或登记提供者 `crawler-provider` 和原 ID `media-crawler`。只把专用 `SERVICE_CREDENTIAL` 注入发布任务。使用已有登记时不要另建 ID。已支持 v2 的 Infra 无需为 Crawler 改文件、重启或发放插件上传令牌。
- **已有服务迁入**先盘点原目录、实际授权、当前有效的工作区绑定和已启用面板。保持 MCP 地址、参数、管理基址、面板及钩子一致。本模板适用于没有额外参数或钩子的原版 Crawler。旧插件转为服务独占时，须仅归属此面板，ID、版本、加载方式和脚本实际字节均一致。缺少原件或目标不同先查明差异，不能改地址或覆盖旧脚本来迁入。

## 2. 准备单份制品

在本仓库根目录使用 Python 3.11+、Node 24、Yarn 1。首次构建用 `yarn --cwd ui_crawler install --frozen-lockfile` 安装依赖。将 `CRAWLER_ORIGIN` 设为平台到采集服务的实际来源，不含路径、凭据和查询串。服务通常使用 HTTPS，本地回环允许 HTTP，开发网桥仅支持私网 IPv4 的 HTTP 8023 端口。

```bash
npm --prefix ui_crawler run build:plugin
export RELEASE_DIR="$PWD/crawler-release"
python3 -IB deploy/0001_platform/prepare.py \
  --service-origin "${CRAWLER_ORIGIN:?}" --version 1.0.0 --release-dir "$RELEASE_DIR"
(cd "$RELEASE_DIR" && sha256sum -c SHA256SUMS)
```

[prepare.py](prepare.py) 从 [service-v2.yaml](service-v2.yaml) 读取 YAML 的 JSON 子集，用标准库离线生成 `service.yaml`、`dist/media-crawler.js` 和 `SHA256SUMS`。仅创建新目录，不联网，不读取平台凭据。插件版本是面板版本，脚本字节改变须换版。把目录连同源代码版本一起留存，发布时使用同一份制品。

- 默认保留 MCP 和面板。首次等价迁入旧的只读面板用此组合。一个来源、两个网络用途、一个插件和十项操作，共 14 条声明规则。
- 在准备命令中追加 `--bridge` 增加两项扩展查询，共 16 条。须先完成 Crawler 数据库迁移 000007、[列授权](reader.sql)和 `CRAWLER_INFRA_BRIDGE=true`。若已有扩展查询，迁入和后续更新都要保留该参数。已具备条件的全新环境可以直接发布此版。
- 面板的 `GET /v1/me` 同时声明 `session.read` 与四项界面提示。`POST /v1/catalog` 按本次获批操作独立执行。批准面板不会批准同路径的扩展请求。

## 3. 用 Infra 原生 CLI 发布

从 Infra 仓库根目录执行 `go build -o ./infra ./control_plane/cmd/infra`，将结果加入 PATH。设置 `PLATFORM_URL` 指向目标平台入口，发布任务由密钥管理注入 `SERVICE_CREDENTIAL`。以下命令从已审核的归档目录执行。

```bash
cd "${RELEASE_DIR:?}"
sha256sum -c SHA256SUMS
infra service status --id media-crawler
infra service preview -f service.yaml
```

**预览会联系平台，不会发布。** 记录 `result.digest`，检查 `migration`、`missing`、`removed`、`affected_bindings` 和 `confirm_digest`。`missing` 仅列出缺少的批准。下面的提交适用于无待替换候选、无影响确认的情况。新建或 v1 首次迁入时 `BASE_VERSION=0`，已有 v2 用 `current.version`。`REQUEST_ID` 使用本次交付的唯一标识。

```bash
sha256sum -c SHA256SUMS &&
  infra service submit -f service.yaml --base-version "${BASE_VERSION:?}" --request-id "${REQUEST_ID:?}"
infra service status --id media-crawler
```

| 状态 | 处理 |
|---|---|
| `pending` 或 `migration=true` | 管理员按版本和摘要核实发布来源、两个网络目标、各来源操作、面板版本和脚本摘要。HTTP 或私网分别核准 MCP 和管理 API 的连接许可。迁入即使没有缺口也要人工确认 |
| 预览有 `confirm_digest` | 核对删除项和受影响绑定，确认后提交时携带 `--confirm-digest`。数量为零也要核对。确认过期时重新预览，使用新请求 ID 和 `--replace-version` 指明被替换候选 |
| 超时或重试 | 先查状态。原样重试保留请求 ID、文件、基准及全部参数。旧回执不能证明仍在运行该版。要取消候选，用 `infra service withdraw --id media-crawler --version N --digest HEX`，传待审版本和摘要 |
| `current` 与预览的目标摘要一致 | 核对实际版本、目录和插件，再从原工作区和新会话验证。CLI 退出成功不能代替此检查 |

## 4. 验收、收权和恢复

1. 用有权的平台用户核对 `/api/mcp-catalog` 与 `/api/plugins`。面板 `media-crawler` 应由 `media-crawler-web` 唯一提供。按清单原样读取 `bundleUrl`，比对归档脚本摘要。首次发布后由普通工作区所有者在 MCP 设置选择 Media Crawler。迁入不改写原工作区，换址后须显式重绑。
2. Agent 只能查询公开能力。面板使用当前会话、同源请求和 `X-Workspace-ID`。共享工作区内切换账号，列表、详情和结果均须属于当前浏览者。扩展通过平台工作区选择与持钥证明访问，站点回执只属于当前用户与浏览器。
3. 只关闭扩展时撤回两项 Bridge 查询，不移除共享管理网络。声明仍选用面板时，禁用插件会影响扩展工作区准入。调整已声明范围内的授权可直接在管理后台操作，新增来源、路径或操作需重新发布。撤权限制新签发，已签凭据最长仍可用 60 秒。
4. 回退时对留存的可信原件重新预览，以当前版本为基准完整提交。保持其他服务配置。已迁入的服务不使用旧版目录 PUT、`--spec-only` 或两步上传。未迁入的历史操作单列于 [v1 说明](V1.md)。

## 隔离验收

在 Linux 上准备 Go、OpenSSL、Python 3.11+、Node、`sha256sum`、Docker 本地镜像 `postgres:16-alpine` 和 `traefik:v3.1`，先构建上面的面板。脚本复用同级 Infra 的测试装配，路径不同可指定 `MEDIA_INFRA_DIR`。只使用一次性数据库、临时回环端口、自签测试证书和合成数据，退出时关闭临时进程和容器。无需平台账号或真实站点材料。

```bash
python3 -IB -m unittest discover -s deploy/0001_platform -p 'test_*.py'
python3 -IBu deploy/0001_platform/accept_v2.py --fresh
python3 -IBu deploy/0001_platform/accept_v2.py
```

第一套从空目录直接发布 16 条规则，无旧策略和手工私网名单。第二套先装原版只读面板，迁入 14 条后再批准两项扩展查询。两套都验证真实平台请求、只读数据库角色、浏览器证明、回执范围和独立收权。原版 Chromium 页面回归另用 `accept.py`，需要构建 Infra `web/dist` 并安装 Playwright Chromium。
