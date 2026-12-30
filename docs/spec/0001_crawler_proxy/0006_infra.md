# Media Crawler 接入 Infra 的实现规格

2026-12-31 · [ServiceSpec v2 接入](#service-v2) · [实际交付范围](#delivery) · [18000 只读发布](../../plan/0001_crawler_proxy/0004_infra.md#local-release) · [开发计划](../../plan/0001_crawler_proxy/0004_infra.md) · [领域边界](../../ddd/crawler_proxy/BOUNDARY.md) · [跨服务评审](../../../../../github/media_infra/docs/spec/0020_media-crawler.md)

用户在浏览器 A 确认抖音甲的详情采集权限，提交任务 J。A 后来登录丁，J 只能继续按甲的原授权执行或停止。不得替换为丁、同一人的其他浏览器账号或另一用户的授权。调用者只看到获准的结果和账号摘要。

## 1. 服务边界与装配

一个 `crawler_proxy` Go 服务提供 HTTP MCP 和管理 API，服务 ID 为 `media-crawler`。Python 每次仅执行一项任务。上游源码留在同级 media_crawler，UI、CLI 均无数据库访问权。以下新路由、配置、迁移、限制和工具名称是首版实现约定。当前已有的 [credential.proto](../../../idl/crawler_proxy/credential.proto)、[job.proto](../../../idl/crawler_proxy/job.proto) 与旧数据库不得被当作已经支持 Infra。

| 位置 | 实现责任 |
|---|---|
| `idl/config/config.proto`、`internal/hertz_infra/config`、`crawler_proxy/main.go` | 增加 infra 部署模式和独立配置，启动时选定路由、身份适配、执行循环 |
| [infra.proto](../../../idl/crawler_proxy/infra.proto)、`biz/handler`、`biz/middleware` | 管理协议及双注解、入口认证和参数翻译。MCP 采用专用 HTTP 适配器，共用业务命令，不经本机 HTTP 回调 |
| `biz/domain/{credential,job}`、`biz/service` | 授权资格、任务状态转换和只读用例。只接收已核验主体、结构化参数和仓储接口 |
| `biz/workflow/{authorize,collect}` | 跨聚合事务、外部账号核验、执行准入、停止及恢复。统一事务上下文，仓储不得各自另开连接提交 |
| `biz/dal/repo`、`migrations` | 条件更新、锁、唯一性、分页与版本化 SQL。禁止 AutoMigrate |
| `biz/shared/engine`、`script/` | 受控启动、任务目录、输出校验和回收。上游不持有本服务数据库权限 |
| `ui_crawler`、[deploy/0001_platform](../../../deploy/0001_platform/) | 面板组件与独立 JS、service.yaml、无密钥运行策略样例。生成物归 `internal/hertz_gen` 和服务 swagger，不手改 |

模式固定为 `local`、`media_agent` 或 `infra`。前两者保留现有 `/v1/*`、默认端口与身份语义。infra 仅挂无敏感信息的 `GET /health`、`POST /mcp` 和下表批准的管理路由。不得同时注册旧路由后仅靠前端隐藏。尤其拒绝旧的凭据直传。测试入口沿用现有测试装配，生产无模拟身份开关。

<a id="identity"></a>

## 2. 运行身份

按 [ServiceSpec 标准](../../../../../github/media_infra/docs/interface/service_spec.md) 使用平台定向身份。配置文件为 [infra.yaml](../../../crawler_proxy/conf/infra.yaml)，支持 `DEPLOYMENT_MODE=infra`、`CRAWLER_INFRA_ISSUER`、`CRAWLER_INFRA_JWKS_URL`、`DATABASE_URL`、`COOKIE_KEY_FILE`、`CRAWLER_DATA`。固定签发者与可信 JWKS 来源，使用独立库、密钥和任务目录，缺配置拒绝启动。沿用 `CRAWLER_PYTHON`、`CRAWLER_SOURCE` 和 `SIGN_SRV_HOST/PORT`。引擎不可用时保留查询，拒绝新执行。只运行一个执行实例。

- 每请求校验 Bearer。仅接受已配置签发者的 ES256 签名，按 kid 查固定公钥集，核对 `purpose=service`、唯一受众 `service:media-crawler`、非空 sub、iat、exp、最长 60 秒、来源、代理、方法和最终路径。未知密钥刷新一次，无法验证拒绝。只记录 correlation_id、policy_revision、操作与安全结果码。
- 本库固定一个签发者，以 sub 原值作 owner_id。更换签发者必须隔离存储或明确迁移。拒绝来自请求体、明文头、用户名或 browser_id 的身份，禁止回退个人 Token、旧身份、匿名或远端 OAuth。
- `source=panel` 要求 `actor=control_plane` 和 workspace_id，资源主体为浏览者。浏览器只传同源会话及 `X-Workspace-ID`，写操作由平台检查 Origin。`source=agent` 要求 `actor=agent_gateway` 和 workspace_id，按工作区所有者判断，session_id 可选。工具名或管理命令必须在 operations 中，并再次判断资源归属。首版拒绝 app 和机器调用。
- `source=bridge` 仅在 `CRAWLER_INFRA_BRIDGE=true` 时接受，固定 `actor=control_plane` 和 `POST /v1/catalog`。要求非空工作区、浏览器 UUID、正数绑定版本、唯一操作和 `body_sha256`，禁止应用或 Agent 会话字段。摘要是未经重编码的原始请求体的 SHA-256 小写十六进制值。Infra 根据 `X-Service-Operation` 限制签名操作并转发原始消息。Crawler [验签](../../../crawler_proxy/biz/shared/infragrant/verify.go)后先核对摘要，再解析消息并核对操作。站点、意图、凭据和返回字段由 Crawler 裁决。摘要格式错误或缺失返回 401，正文与签名不符返回 403。
- Agent 凭据不能单独证明共享会话的实际阅读者。默认只开无个人数据的能力发现。私有工具需可信的披露授权，缺少该能力时即使已绑定、直接调用或猜中 ID 也拒绝。个人账号与托管账号之间不自动授予代理权限。面板查询本人资源可独立验收。

<a id="contracts"></a>

## 3. 对外接口和工具

本节列出服务协议能处理的命令。本轮只按 [v2 范围](#service-v2)开放读取，服务内具备的写命令和后续目标受各自前置条件约束。平台运行策略按最终方法与路径精确匹配。管理 API 基址 `https://crawler.example.com/v1`，使用固定路径，资源 ID 进入请求体。示例域名仅用于离线验证。

| 客户端请求 | 上游 | 请求与成功结果 |
|---|---|---|
| 工作区 MCP 代理 | POST /mcp | Streamable HTTP JSON。支持 initialize、notifications/initialized、tools/list、tools/call。每个请求鉴权，握手不缓存业务权限 |
| GET /_saas/media-crawler/me | GET /v1/me | `session.read`，返回 `{id,workspace_id,operations}`。只展示该主体获准的界面动作，实际调用独立校验 |
| POST /_saas/media-crawler/catalog | POST /v1/catalog | 单个 `{operation,arguments}`。按操作解析严格类型，成功 `{data:...}`，面板单项提交受理后 HTTP 202。扩展仅接受以下两个查询 |

**CookieBridge 专用只读命令。** 业务体沿用单个 `{operation,arguments}`。仅接受以下两项。成功响应包含 `correlation_id` 和 `data`。统一使用只读快照的数据库时刻 `as_of`，不回传账号原文、证明或站点材料。站点登录固定为未检测，允许的写操作为空。详见[授权状态与回执](../../ddd/crawler_proxy/domain/0001-credential/credential.md)。

| 操作 | arguments | 成功时的 data |
|---|---|---|
| `list_crawl_site_statuses` | `platforms`，限 dy、xhs、ks、bili、wb、tieba、zhihu 中 1 至 7 个不重复站点 | `as_of,items`，按输入顺序逐站返回。只有证实无记录才显示 none |
| `get_crawl_site_receipt` | `platform` 加 `intent_id` 或 `credential_id` 两个 UUID 之一 | `as_of,receipt,site`，本人、本浏览器和该站点范围内无此回执时统一返回 404 |

工具和面板共用下列操作名、输入与业务校验。MCP 通过 `name/arguments` 传参，发现清单只含允许的工具。面板可见性还需取会话操作、实际策略与本地可用能力的交集。账号管理不提供给模型。

| 操作 | 输入 | 返回与权限 |
|---|---|---|
| `list_crawl_capabilities` | 空对象 | 已验证的 platform、operation、comments、max_items 组合与执行是否就绪。无账号信息 |
| `list_crawl_accounts` | platform、operation、comments | 仅可用的 `credential_id,platform,label,expires_at`，label 脱敏。无密文、账号原始标识或 Cookie |
| `list_crawl_jobs` | limit、offset，可选 status | 过滤后 items、total。单项含 job_id、platform、operation、status、partial、error_code、created_at、finished_at |
| `get_crawl_jobs` | job_ids，1–20 个 UUID | 按序逐项返回任务视图或 not_found |
| `list_crawl_results` | job_id、limit、offset | 任务状态、partial、items、total。只返回 item_index、kind 和按类型批准的字段 |
| `get_crawl_submission` | request_key | 按本人稳定请求键核对原任务状态，未找到不推断其他用户的受理情况 |
| `submit_crawl_jobs` | items，1–5 项，每项见下例 | 逐项返回 job_id、status、是否重放。仅在通过实际写授权及业务确认后开放，首版生产 Agent 关闭 |
| `cancel_crawl_jobs` | job_ids，1–20 个 UUID | 逐项返回当前状态。已终止返回原状态，运行中可返回 cancelling。首版生产 Agent 关闭 |
| `list_crawl_authorizations`、`revoke_crawl_authorization` | 前者分页，后者 credential_id | 仅本人面板。历史授权摘要或原凭据终止状态、待停任务数，不能更换目标 |
| `begin_crawl_authorization`、`confirm_crawl_authorization`、`get_crawl_authorization` | 见第 4 节 | 用户确认用例，签发协议确定前仅验证服务内命令，不加入正式策略或工具清单 |

单项面板提交示例，标识均为合成值。

```json
{"operation":"submit_crawl_jobs","arguments":{"items":[{"request_key":"demo-detail-01","credential_id":"00000000-0000-4000-8000-000000000001","platform":"dy","operation":"detail","params":{"urls":["7704183921949315514"],"max_items":1,"comments":false}}]}}
```

- 仅允许受支持的组合。detail 要求 1–100 个本站目标，每项最多 4096 字节。search 要求非空关键词，最多 1000 字节。两者互斥。max_items 默认 20，范围 1–100，comments 默认 false。固定首个验证用例为抖音单条详情，其他站点与操作逐项通过后加入能力清单。
- limit 默认 20，范围 1–20，offset 非负，时间使用 UTC RFC3339。请求及响应分别限 1 MiB。大结果缩小分页并返回 next_offset，单项仍超限报 result_too_large。禁止静默截断、透传原始 payload_json、内部路径或日志。
- 结构错误、未知字段、空批、重复写键或重复取消目标在副作用前整批拒绝。独立业务项逐项提交，按输入序号给出 `{index,data}` 或 `{index,error:{code,retryable}}`。混合结果返回 200，提交全部受理返回 202。MCP 正常响应使用工具内容表达结果，协议错误与工具执行错误分开。
- HTTP 失败统一 `{error:{code,retryable},correlation_id}`。401 身份无效，403 来源或操作未授权，404 资源不存在或不属于本人，409 引用失效或请求键冲突，413 体积超限，415 请求媒体类型不支持，422 参数错误，503 身份依赖、存储或引擎不可用。提交结果未知先核对回执，不向调用者暴露内部异常。

<a id="p1"></a>

### P1 接口对照与验收样例

2026-12-29 已在独立进程验证 [Infra 装配](../../../crawler_proxy/main.go)、[管理入口](../../../crawler_proxy/biz/handler/infra/)和[只读查询](../../../crawler_proxy/biz/service/job/)。当前路由如下。生成的 [OpenAPI](../../../crawler_proxy/swagger/openapi.yaml) 包含三种部署的接口并集，实际开放范围由[路由装配](../../../crawler_proxy/router.go)决定。

| 路由 | local / media_agent | infra |
|---|---|---|
| `GET /health` | 保留原语义 | 无认证，仅 `{"status":"ok"}` |
| `GET /v1/me` | 只返回 `id` | 复用 IdentityView，增量返回 `workspace_id`、`operations`，需 `session.read` |
| `POST /v1/catalog` | 404 | 默认策略仅给四个读取命令，其他操作见下表 |
| 旧凭据、任务 REST 路由 | 保留 | 未注册，返回 404 |
| `POST /mcp` | 未注册 | 已接入，Agent 仅可发现公开能力 |

面板令牌须有 `source=panel`、`actor=control_plane` 和工作区。所有者固定取 `sub`，不按工作区、请求头或浏览器 ID 重新指定。样例使用合成用户 alice，省略 Authorization 值和真实追踪标识。

**允许**　`POST /v1/catalog`，令牌包含 `list_crawl_capabilities`。

```json
{"operation":"list_crawl_capabilities","arguments":{}}
```

HTTP 200。当前没有可执行的站点授权，`ready` 固定为 false。

```json
{"data":{"items":[],"ready":false}}
```

**拒绝**　同一路径，令牌缺少 `get_crawl_jobs`。在查库前返回 HTTP 403。

```json
{"operation":"get_crawl_jobs","arguments":{"job_ids":["00000000-0000-4000-8000-000000000001"]}}
```

```json
{"error":{"code":"forbidden","retryable":false},"correlation_id":"test-call"}
```

- `list_crawl_jobs` 在数据库中按本人和状态筛选，计数和分页使用同一个只读快照。按创建时间倒序、任务 ID 升序排列。尚未完成时省略 `finished_at`。
- `get_crawl_jobs` 保持输入顺序，`index` 从 0 开始。混合批次中的外人 ID 和不存在的 ID 均为 `not_found`。`list_crawl_results` 单独查询此类任务统一返回 404。
- 结果按 `item_index` 排序。`fields` 是字符串映射。首批仅返回抖音的 `platform`、合法的 `aweme_id`、`observed_at`、视频标题或商品观察标记。`has_product` 仅在标记与商品数组一致时返回 `"true"` 或 `"false"`，缺少观察时省略。未审核的类型显示 `unknown`，不返回原始内容、凭据或任务参数。
- 输入使用 IDL 的原始字段名和 JSON 类型。重复字段、未知字段、null、用字符串传分页数字均返回 422。请求和响应分别限制为 1 MiB。大页缩减后按 `next_offset` 续读，单项超限返回 413。

<a id="delivery"></a>

### P2–P6 实际交付范围

[管理 IDL](../../../idl/crawler_proxy/infra.proto) 包括以下操作。每个请求取平台签名中的操作集合与本地开放范围的交集。默认发布声明及示例策略仅开放第一行。测试中的签发者、授权核验方和模拟执行器不编入正式服务。

| 操作 | 服务端约束 | 结果 |
|---|---|---|
| `list_crawl_capabilities`、`list_crawl_jobs`、`get_crawl_jobs`、`list_crawl_results` | 面板按本人读取。MCP 只允许第一项，即使签名包含其他命令也不能直接调用 | 见 P1 样例 |
| `list_crawl_site_statuses`、`get_crawl_site_receipt` | 仅限 `bridge=true`，校验操作和原始请求体摘要。站点及引用由服务按本人、本浏览器过滤 | 站点摘要或回执与现状，见[只读命令](#contracts) |
| `list_crawl_accounts`、`list_crawl_authorizations`、`get_crawl_authorization` | 面板另行批准，按本人及授权 ID 或意图查询。账号列表还校验站点、用途和到期时间 | `items` 或 `authorization`，不含材料和原始账号 |
| `get_crawl_submission` | 按本人和 `request_key` 查任务，停写期间仍能对账 | `submission` |
| `revoke_crawl_authorization`、`cancel_crawl_jobs` | 要求 `manage=true` 和对应签名。重复撤销不影响新授权 | 授权摘要含 `stopping`，任务按下标返回状态 |
| `begin_crawl_authorization`、`confirm_crawl_authorization` | 需安装可信核验方、独立密钥并启用执行。开始接收 `browser_id,platform,purposes,expires_at`，确认接收 `intent_id,proof_ref` | `intent_id,confirm_before` 或 `authorization` |
| `submit_crawl_jobs` | 同上，必须有可用执行器与有效的原授权。首个受控用例仅接受 dy/detail，单条 15–25 位数字 ID 或官方 `https://www.douyin.com/video/<id>`，关闭评论 | 全部受理返回 202，部分失败返回 200，单项失败使用对应状态码 |

**当前启动边界。** [服务装配](../../../crawler_proxy/infra.go) 通过 [Verifier](../../../crawler_proxy/biz/workflow/authorize/authorize.go) 接收可信核验实现。当前构建没有经过批准的实现，`execute=true` 时拒绝启动，不能靠环境变量启用模拟证明。默认服务不读写密钥或执行目录。无工作进程或引擎不可用时，能力返回未就绪，查询和回执独立运行。

**授权差异。** 在原意图表上增加待确认的用途与期限两列，用来与证明逐项比对。新意图最长 5 分钟有效，不能越过授权到期时间。旧模式保留原接口，同时排除带意图的授权和带请求键的任务。旧模式可继续使用原数据库。启用扩展查询或升级 Infra 确认程序前，先应用 000007。

**执行和保留。** 单个调度实例持有 PostgreSQL 会话锁，子进程继承私有目录中的文件锁。重启时沿用同一主机和目录，先确认旧进程已退出。Infra 输出在写入前重建白名单字段，只保留经审核的内容摘要和必要的商品观察数值。未知价格保存 null，零价仍为 0。数据库提交确认后清理本次创建的临时目录，未知提交先核对终态，不改用新账号或重新请求站点。查询端再次过滤，商品细节、评论、媒体链接不开放给面板。

<a id="credential"></a>

## 4. Credential 和逐站授权

对应[凭据模型](../../ddd/crawler_proxy/domain/0001-credential/credential.md)与[授权流程](../../ddd/crawler_proxy/workflow/0004-authorize/authorize.md)。已增加 [000005](../../../crawler_proxy/migrations/000005_account_authorizations.up.sql)、[000007](../../../crawler_proxy/migrations/000007_authorization_confirmed_at.up.sql) 及配对 down 文件。确认时刻由确认事务中的数据库插入语句记录，旧记录不回填。保留 000001–000004 不改，所有新增约束先用旧库样本和空库双向验证。

| 表 | 字段及约束 |
|---|---|
| account_authorizations（新增） | `owner_id text, device_id uuid, platform text` 联合主键。`pending_intent_id uuid, confirm_before timestamptz, pending_purposes text[], pending_expires_at timestamptz` 四列同空或同非空，非空意图唯一 |
| credentials（已有） | `id uuid` 主键，`owner_id text, device_id uuid, platform text, encrypted_cookie bytea, status text, updated_at timestamptz`。保留 active 部分唯一索引 (owner_id,device_id,platform) 和按用户、平台查询索引 |
| credentials（增量） | `intent_id uuid, account_ref text, purposes text[], expires_at timestamptz`。非空 intent_id 唯一，旧记录可全空。Infra 写入要求全部有效，purposes 非空，仅读取完整记录。状态沿用 active、invalid、revoked |

1. **开始。** 以本人 browser_id（映射 device_id）、platform、purposes、请求的有效期发起。首次插入授权根，冲突后锁同一行。写入服务生成的 intent_id 和 confirm_before，旧待确认意图失效，原有效许可不因开始新流程失效。提交后再核验站点账号，向用户展示接收主体、来源、账号、用途、期限、撤销入口。
2. **确认。** 输入 intent_id 和可验证的用户确认证明引用。核验方必须将证明绑定到本次意图、主体、来源、站点、账号、用途和期限。禁止从工具参数推定同意。外部核验在事务外完成，事务内重验待确认版本、时限及证明匹配。相同意图已消费时比较授权内容，一致返回原 credential_id 及当前状态，不一致报 409。查回执按本人和 intent_id，丢包后先查再操作。
3. **生效。** 锁授权根，再锁指定旧凭据，再按任务 ID 顺序锁关联活动任务。原引用置 revoked，排队任务转 cancelled 并填 finished_at，运行任务转 cancelling。用新 UUID 插入新凭据，清空当前意图。在同库事务中一起提交，失败一起回滚。禁止沿用旧版原地覆盖逻辑。已明确换号或失效时，即使新授权未成功也单独执行停用。
4. **撤销和失效。** 本人主动撤销写 revoked，确认退出、切号或过期写 invalid。仅当前引用变更才清除待确认意图并执行同一组任务状态变更。晚到旧 ID、重复请求返回原终态，不能撤销新引用。到期扫描走同一用例，查询、受理和执行时独立检查当前时间。提交后通知执行器，轮询持久标记兜底。撤销已提交与进程已退出分开报告。
5. **用途。** 账号选择、任务提交和实际执行均要求本人、同站点、指定账号仍可核验、未过期、active、允许对应操作及评论用途。接受任务不释放材料。只有执行准入通过后，单次执行器才可以取得指定材料。禁止账号池回退。授权材料不得进入 Agent、面板、任务、日志和诊断。

**待外部确认的边界。** CookieBridge 与 Infra 之间的站点证明交付、可离线使用的期限、失效通知和保留期尚未确定。现有服务凭据仅证明调用身份。未接通可信核验方时，确认操作不可用，不接收浏览器直接提交的站点秘密。可用合成证明覆盖状态机，不允许在生产配置中启用测试核验方。

<a id="job"></a>

## 5. CrawlJob 与异步执行

对应[任务模型](../../ddd/crawler_proxy/domain/0002-crawl_job/crawl_job.md)与[采集流程](../../ddd/crawler_proxy/workflow/0001-collect/collect.md)。已增加 [000006](../../../crawler_proxy/migrations/000006_job_request_keys.up.sql) 及配对 down 文件。

| 表 | 字段及约束 |
|---|---|
| jobs | `id uuid` 主键，`owner_id text, credential_id uuid, platform text, operation text, params jsonb, status text, error_code text, partial boolean, created_at timestamptz, finished_at timestamptz`。保留已有队列和用户索引。增 `request_key text`，非空时 `(owner_id,request_key)` 唯一。增 `(owner_id,credential_id)` 部分索引，覆盖 queued、running、cancelling |
| job_results | 保留 `job_id uuid, item_index integer, kind text, payload jsonb`，主键 (job_id,item_index)，只关联本库 jobs.id。按所属任务核权再查询。无跨库外键 |

| 步骤 | 提交条件与外部动作 |
|---|---|
| T1 受理 | 先做权限与结构校验。Infra 每项 request_key 必填，1–128 个 ASCII 字母、数字、点、下划线或连字符。按本人和键查回执，比较 credential_id、platform、operation 与补齐默认值后的参数，目标顺序保留。同参复用，异参 409。新请求按第 4 节锁顺序检查授权后写 queued。唯一冲突回滚后重读比较。提交后才返回 job_id |
| T2 领取 | 单调度者按 created_at、id 领取最早 queued，锁行并条件更新 running 后提交。此处不持任务锁再反向申请授权锁。已领取的任务不重复启动 |
| T3 准入 | 先锁授权和原凭据，再锁任务，重验 running、账号、允许操作与期限。失效则失败，已取消优先。事务提交成功后才交付材料，启动前再检查停止标记。禁止在事务内等待外站 |
| T4 停止 | 排队取消直接 cancelled，运行中变 cancelling，重复返回已有状态。撤销引起的停止标记在授权事务内提交。执行器每 250 毫秒检查停止标记与到期，最长运行 10 分钟，停止后给 5 秒收尾，确认退出后导出可用结果。已发出的外站请求无法撤回 |
| T5 完成 | 锁任务，只允许 running 或 cancelling 提交。先有 cancelling 则 cancelled 优先，否则依据有效输出写 succeeded 或 failed。结果、错误码、partial、finished_at 与终态同事务，失败不留半批。终态拒绝迟到结果，已提交成功不被后到撤销覆盖 |

- **重试与恢复。** 回执保留至少覆盖任务存续期和允许的重试窗口，窗口未确定前不清除去重记录。未知结果先按键查询。保存结果失败可重试同一已验证输出，先查终态，禁止再次采集。重启确认旧执行器退出后，遗留 running、cancelling 转 interrupted，queued 重新核验。禁止多副本并行使用当前全库恢复逻辑。
- **进程边界。** 沿用 [进程适配](../../../crawler_proxy/biz/shared/engine/process.go) 的单任务目录、标准输入、独立 SQLite 和结果导出。仅向受控执行器交付最少材料。缺失或损坏输出不报成功。结果提交可确认后才清理临时文件。日志记录任务 ID、阶段、状态和错误码，不记录请求原文。
- **结果。** 非成功且保存了至少一项时 partial=true。无明确商品观察为未知，明确无商品才返回空集，保留零价与缺价的差异。详情只投影站点、内容标识、标题、可公开来源和观察时间等批准字段。评论、商品、媒体地址各自审核。单任务结果按 item_index 升序，列表按 created_at 降序和 id 排序。所有分页与总数先做同一归属过滤。
- **降级。** 旧模式仍允许无请求键提交。新模式禁止旧版无键写入。回滚应用时先停写与领取，核对在途任务，保留扩展列和授权记录。存在新数据时禁止通过 down 删除授权或去重事实来回退。

<a id="publish"></a>

<a id="service-v2"></a>

## 6. ServiceSpec v2 只读接入

**2026-12-31 · 已实现并通过两套隔离验收。** [发布说明](../../../deploy/0001_platform/README.md) · [跨服务评审](../../../../../github/media_infra/docs/spec/0020_media-crawler.md#crawler-v2) · [发布与三种调用时序](../../ddd/crawler_proxy/workflow/0005-infra-access/infra-access.md) · [接入标准](../../../../../github/media_infra/docs/interface/service_spec.md)

保留一个公共服务 `media-crawler` 和两个业务领域。沿用提供者 `crawler-provider`。注册、审批、版本、插件分发和网络许可由现有平台管理。服务端绑定固定签发者及 JWKS，仅接收定向服务凭据。[v2 制品准备](../../../deploy/0001_platform/prepare.py)离线生成完整声明和单文件脚本。线上使用 Infra 原生 CLI 或 SDK。保留[旧版工具](../../../deploy/0001_platform/register.py)仅供 v1 基线和迁移测试。现有 18000 实例尚未在此次交付中切换。

### 提供者要交付的完整声明

[实际模板](../../../deploy/0001_platform/service-v2.yaml)以 YAML 的 JSON 子集保存。下方用相同语义的块格式展示。来源须替换成目标环境实际可达的独立来源。原有面板和工作区迁入时沿用原地址、参数、面板和制品。以下是三个入口都已具备条件时的单份声明。若现网只有 MCP 和面板且扩展尚未准备好，首次仅省略最后一个 `source: bridge` 条目及其所属字段，随后重新提交包含全部入口的完整声明。

```yaml
apiVersion: nap.service/v2
id: media-crawler
label: Media Crawler
description: 用 list_crawl_capabilities 查询当前可用的采集平台、操作和执行器就绪状态。Agent 仅能查询公开能力，不能读取个人任务、结果或发起采集。
group: Tools
mcp:
  url: https://crawler.example.com/mcp
saas_url: https://crawler.example.com/v1
ui_panel: media-crawler
plugin:
  id: media-crawler-web
  version: "1.0.0"
  lazy: true
  bundle: ./dist/media-crawler.js
access:
  - source: agent
    operations: [list_crawl_capabilities]
  - source: panel
    method: GET
    path: /v1/me
    operations: [session.read, list_crawl_capabilities, list_crawl_jobs, get_crawl_jobs, list_crawl_results]
  - source: panel
    method: POST
    path: /v1/catalog
    operations: [list_crawl_capabilities, list_crawl_jobs, get_crawl_jobs, list_crawl_results]
  - source: bridge
    method: POST
    path: /v1/catalog
    operations: [list_crawl_site_statuses, get_crawl_site_receipt]
```

| 调用方 | 平台入口与服务端实际路由 | 服务判定 |
|---|---|---|
| 已绑定的 Agent | Agent Gateway 按目录转至 `POST /mcp` | [MCP](../../../crawler_proxy/biz/handler/infra/mcp.go)只暴露能力查询。`agent` 声明只写来源和操作，不配置 App 私有签名、工作区所有者或应用 ID |
| 面板当前浏览者 | 同源 `GET /_saas/media-crawler/me` → `GET /v1/me` | [会话](../../../crawler_proxy/biz/handler/infra/access.go)要求 `session.read`，其余四项供[页面](../../../ui_crawler/src/domains/infra/lib/api.ts)判断可显示的功能 |
| 面板当前浏览者 | 同源 `POST /_saas/media-crawler/catalog` → `POST /v1/catalog` | 这四项须在 POST 再声明并获准。服务核验实际操作、本人任务和允许输出的字段。实际收权以 POST 为准，调整展示时同步修改 GET 提示 |
| 配对浏览器 | DPoP 请求 `POST /_saas/media-crawler/catalog` → `POST /v1/catalog` | [来源验签](../../../crawler_proxy/biz/shared/infragrant/verify.go)和[分派](../../../crawler_proxy/biz/handler/infra/infra_service.go)核对浏览器、绑定版本、原始请求字节摘要与唯一操作。只能按本人和本浏览器读取状态与精确回执 |

面板带 `X-Workspace-ID` 和当前用户的网页会话。扩展向 `POST /api/bridge/workspaces` 选择普通工作区，每次另交持钥证明、启动标识、工作区及 `X-Service-Operation`，不使用网页 Cookie。请求体为至多 16 KiB 的 UTF-8 JSON。平台不解读业务字段。服务核实外层操作和请求体中的 `operation` 完全一致后才读取数据。

### 迁入与审批

1. **管理员**核实登记和旧服务归属。已有 ID 不另建新目录项。专用 `SERVICE_CREDENTIAL` 只交给发布任务。手工安装共享插件时的管理员身份、运行时短凭据和桌面连接凭据分别保管。
2. **发布者**随声明提供相对路径下的单文件 JS。用通用 `infra service status --id media-crawler` 及 `infra service preview -f service.yaml` 比对当前版、候选和影响。用 `infra service submit` 指定同一文件、基准和唯一请求 ID。无当前版的旧目录以基准 0 迁入，已有当前版用实际版号。`migration=true` 须由管理员确认，不能依赖自动切换。
3. **管理员**核对来源、MCP 与管理 API 各自的网络范围、独占插件和逐项操作。使用私网地址须分别批准两个用途。已有只读面板等价迁入时，插件应为已启用的单一归属，实际脚本、版本、面板和 `lazy` 逐项相符。变更字节必须换插件版本。切换前既有目录和安装仍可独立核对。
4. **使用方**核对 `current` 和目录、脚本后，从原工作区与新会话分别调用。只调整已声明的调用者或网络许可可走管理员在线授权。增加来源、操作或路径需要重新发布。插件、网络和运行授权不能代替服务端业务授权。

### 启用扩展的独立条件

[18000 旧记录](../../plan/0001_crawler_proxy/0004_infra.md#local-release)只证明当时的任务和结果表可读。当时的库版本为 6。启用前核实当前库，应用 [000007](../../../crawler_proxy/migrations/000007_authorization_confirmed_at.up.sql)，按[列权限说明](../../../deploy/README.md#infra)使用 [reader.sql](../../../deploy/0001_platform/reader.sql) 只向只读角色增加状态查询所需的元数据列，并在采集服务启用 `CRAWLER_INFRA_BRIDGE`。历史记录缺少确认时刻要保持未知。不得授权读取原始账号、密文或写库。先确认实际可用，再发布 Bridge 行并授权。

`CRAWLER_INFRA_MANAGE`、`CRAWLER_INFRA_EXECUTE` 保持关闭。[当前启动程序](../../../crawler_proxy/main.go)没有传入受信站点核验方，[服务装配](../../../crawler_proxy/infra.go)拒绝在此前提下启动真实执行。不得以平台登录、查询成功或一次历史回执代替站点同意。独立 App、站点写入、任务提交、取消、工作区删除钩子均不在本次声明内。

### 取舍、验证与待确认

- 选择一份声明按来源隔离。单独给扩展再建服务会重复配置工作区和归属。所有入口共用管理基址和面板可用性约束，撤权优先针对具体操作。服务停用独立于站点许可。
- 以 Infra `6f476dd6`、Crawler `3533f36` 和最新接入文档核对。临时测试调用通用 CLI 的本地制品准备、服务端解析及 Identity 的在线授权计算。原只读范围生成 14 条规则，加入两项 Bridge 查询后为 16 条，其中一个来源、两个网络目标、一个插件、十二项操作。此处为声明展开数，`missing` 取决于现有批准。
- 本地 `media-crawler-web@1.0.0` 脚本 SHA-256 为 `8c0b918258e88c9d491d5bf233e41658fb310cf59a78af999453022aef943546`，与旧发布记录一致。仍须现场核对启用状态、归属、已安装字节和网络地址。
- [隔离验收](../../plan/0001_crawler_proxy/0004_infra.md#service-v2)已覆盖无文件首次登记、旧目录等价迁入、共享工作区两人隔离、同人两份浏览器隔离、跨来源拒绝、撤销一项查询仍可调用其他入口、面板停用对扩展准入的影响和旧回执不能恢复权限。若实际环境已具备两项扩展查询，迁入应保留并分别验收。旧文件和脚本只作为未迁入环境的基线。

### 历史基线 · v1 文件模式

以下发布命令和策略仅适用于尚未迁入的旧环境。已由 v2 管理的服务使用上文的完整声明和在线授权。

普通工作区的日常发布使用[带面板声明](../../../deploy/0001_platform/service-panel.yaml)。仅工具声明供预检和回退。两份声明均遵循 [ServiceSpec](../../../../../github/media_infra/docs/interface/service_spec.md)，共用同一服务 ID 和说明。说明进入已绑定且获准的 Agent 提示词，不能暗示工具可读取个人任务。禁用绑定、修改目标或收回 Agent 权限后，下次拉取配置应移除说明。

[发布工具](../../../deploy/0001_platform/register.py)将实际来源写入完整声明，带面板时附加已审核的版本和本地脚本 SHA-256。生成的声明、脚本与校验文件可归档。默认只调用 CLI 离线校验。提交同一 ID 会替换整条目录记录，仅工具版会移除面板关联。

```yaml
apiVersion: nap.service/v1
id: media-crawler
label: Media Crawler
description: 用 list_crawl_capabilities 查询当前可用的采集平台、操作和执行器就绪状态。Agent 仅能查询公开能力，不能读取个人任务、结果或发起采集。
group: Tools
mcp:
  url: https://crawler.example.com/mcp
```

面板交付时在同一声明追加以下字段。`ui_crawler` 复用宿主 React 与 ReactDOM，通过 `window.tos.registerPanel` 注册 `media-crawler`，接收 workspaceId 和 instanceId。独立打包单文件 JS，禁用本机固定 Token 代理。切换用户或工作区清空缓存，中止旧请求，页面轮询终止不取消任务。

```yaml
saas_url: https://crawler.example.com/v1
ui_panel: media-crawler
plugin:
  id: media-crawler-web
  version: "1.0.0"
  lazy: true
  bundle: ./dist/media-crawler.js
```

完整制品见[工作区接入目录](../../../deploy/0001_platform/README.md)。以下为面板只读阶段的独立策略示例。生产合并到已有配置，保留其他服务。MCP 单独发布时去掉 saas_url、ui_panel、routes。管理入口的 session.read 用于读取当前身份，列出的其他权限仅控制界面提示。开放写入时同时核对 catalog 操作清单与服务端业务开关。

```json
{
  "issuer":"https://infra.example.com",
  "services":[{
    "id":"media-crawler","provider_id":"crawler-provider",
    "grant_revision":"1","policy_revision":"2","enabled":false,
    "mcp_url":"https://crawler.example.com/mcp",
    "saas_url":"https://crawler.example.com/v1","ui_panel":"media-crawler",
    "agent":["list_crawl_capabilities"],
    "routes":[
      {"method":"GET","path":"/v1/me","panel":["session.read","list_crawl_capabilities","list_crawl_jobs","get_crawl_jobs","list_crawl_results"]},
      {"method":"POST","path":"/v1/catalog","panel":["list_crawl_capabilities","list_crawl_jobs","get_crawl_jobs","list_crawl_results"]}
    ]
  }]
}
```

管理员在发布许可中批准提供者、修订号和来源，将服务加入 INTERNAL_SERVICE_IDS 及 SERVICE_POLICY_FILE。预留时 enabled=false。发布方用注册令牌向 Infra 发布，上传插件另需管理员授权。目录、策略与工作区的服务键和完整 URL 必须一致。核对目录、插件归属和版本后才启用策略。普通工作区按服务 ID 启用。托管场景待授权确认后仅给需要采集能力的角色绑定，不声明 identify_caller，不设置工作区删除即删除个人数据的钩子。回退时保留预留项、关闭策略，已签凭据可能再有效 60 秒，紧急停用还须关闭服务端入口与新任务领取。
