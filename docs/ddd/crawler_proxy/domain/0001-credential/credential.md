---
name: credential
description: 管理个人站点授权、凭据引用及使用资格
dependencies: []
related_workflow: [authorize, collect, site-authorization, infra-access]
---

## 一句话职责

确定某个所有者在指定站点授权了哪个账号、允许的用途和期限，以及某次授权能否继续使用。

## 边界

### 做什么

核实所有者范围内的确认意图，管理凭据版本、失效、撤销和可用账号视图。已有授权命令受[部署开关与权限](../../../../spec/0001_crawler_proxy/0006_infra.md#delivery)约束。CookieBridge 定向查询默认关闭，启用条件见[只读部署](../../../../../deploy/README.md#infra)。

### 不做什么

系统登录由身份边界负责，站点身份由站点适配器核验。任务停止归 crawl_job。浏览器来源只作区分，不能证明所有权。

## 能力清单

| 能力 | 说明 | 对外接口/函数 |
|---|---|---|
| 旧模式同步 | 仅 local、media_agent | `UploadCredential` |
| 逐站授权 | 开始、确认、核对回执 | [面板操作](../../../../../crawler_proxy/biz/handler/infra/authorizations.go) `begin_crawl_authorization`、`confirm_crawl_authorization`、`get_crawl_authorization` |
| 列表与撤销 | 本人元数据和指定引用 | `list_crawl_accounts`、`list_crawl_authorizations`、`revoke_crawl_authorization` |
| 失效 | 到期或可信失效信号 | [授权流程](../../../../../crawler_proxy/biz/workflow/authorize/authorize.go)的 `Invalidate` 与到期检查 |
| 执行核验 | 仅向获准的执行任务释放指定材料 | [Authorizations](../../../../../crawler_proxy/biz/service/credential/authorization.go) 的准入与执行核验 |
| 本浏览器的站点授权状态 | 仅返回签名主体及来源下的指定站点摘要 | [Catalog](../../../../../idl/crawler_proxy/infra.proto) 的 `list_crawl_site_statuses` 和 `get_crawl_site_receipt` |

### 在 ServiceSpec v2 中可以查询什么

[三种调用来源](../../workflow/0005-infra-access/infra-access.md)共用服务，个人站点授权只在 `bridge` 的 `POST /v1/catalog` 下开放下列查询。当前声明不含账号列表、授权写入、撤销或执行凭据读取。即使应用或 Agent 与当前访问者同名，也不能走此查询。

| 操作 | 可信范围和请求条件 | 读模型与失败含义 |
|---|---|---|
| `list_crawl_site_statuses` | 签名中的本人、浏览器，提交 1 至 7 个不重复的支持站点 | 同一读快照返回各站点的状态和确认进度。未找到、未知、当前不可用分别处理。登录未检测不代表已退出 |
| `get_crawl_site_receipt` | 同一主体与浏览器、单个站点，以及 `intent_id` 或 `credential_id` 二选一 | 查询指定回执及该站点当前状态。越界引用与不存在一致，不以最近一次成功代替。历史确认时间缺失时不得补造 |

[站点读取](../../../../../crawler_proxy/biz/service/credential/site.go)按 `Owner + BrowserSource + 站点` 确定范围。签名绑定版本用于识别本次连接，工作区只约束本次请求。换工作区重新准入，换用户或浏览器不能继承原查询。服务停用、撤回 Bridge 许可、断开桌面配对都不会把业务授权改写为已撤销。只读事务不加载账号原文或站点密文，也不触发重新授权。

## 聚合与不变量

| 聚合根 | 包含对象 | 一致性边界 | 核心不变量 |
|---|---|---|---|
| AccountAuthorization（Infra） | 当前确认意图、历次 Credential 实体、SiteAccount 与用途和期限值对象 | 同一 Owner、BrowserSource、站点 | 同时最多一份 active。确认只能消费一次。重新授权产生新 ID，已终止引用不可复用 |
| Credential（旧模式） | 来源、站点、状态与密文 | 单次同步或撤销 | Owner 固定，撤销后新建引用。此模式的数据不作为 Infra 的授权依据 |

授权根按来源范围串行维护，无须加载全部历史。只凭浏览器标签、站点昵称或最后一份可用凭据不能推定当前账号。任务只引用选定的 Credential ID。

| 状态 | 允许变化 |
|---|---|
| 待确认意图 | 确认后消费，或因拒绝、到期、被替代、撤销而作废。意图本身没有使用权 |
| active | 当前时间早于期限，且账号、用途、所有者和站点都匹配才可用 |
| invalid / revoked | 终止。分别表示失效和主动停止授权，禁止恢复或改绑 |

### 授权回执与站点授权状态

**AuthorizationReceipt 是值对象。** 由已消费意图和该次不可替换的凭据记录给出，包含本次引用、站点、脱敏授权标签、用途、可核实的确认时间和期限。没有独立生命周期。确认事务提交后回执才成立。用户同意、请求发出、T1 登记和站点核验成功都不足以单独证明提交。

**SiteAuthorizationStatus 是读模型。** 同一次读取按可信 Owner、BrowserSource 和站点精确限域，使用同一快照与服务端判断时刻。每个站点保留以下独立信息，不新增“已同步”聚合。

| 信息 | 取值规则 |
|---|---|
| 当前许可 | 只认本来源且 `intent_id` 非空的记录。当前 active 未到期才可能有效，按具体用途再判。已到截止时刻立即不可用。revoked 显示已撤销，invalid 显示已失效，无明确成因时不宣称网站登出 |
| 最近成功授权 | 当前有效引用优先。没有有效引用时取最近可确定的成功记录和当前终态。无历史才是“从未授权”。历史有多条且顺序不可证时返回“无有效授权，最近记录待核实”，不按更新时间或随机 ID 猜测 |
| 新授权进度 | 未过期的意图只说明已发起。站点确认页面已就绪且能核对账号、用途和期限时才提示“待你确认”。新意图与旧许可可并存，意图到期不改变旧许可 |
| 本次结果 | 仅在同一所有者、来源和站点内按精确意图或凭据引用裁定。成功回执与现行授权分别返回。查询超时、迟到、丢失或暂未查到都不能断言写入失败 |

## 领域事件

无对外事件。授权停止与任务停止标记由同库流程协调。

## 数据模型

[迁移 000005](../../../../../crawler_proxy/migrations/000005_account_authorizations.up.sql)已包含意图及许可约束。[迁移 000007](../../../../../crawler_proxy/migrations/000007_authorization_confirmed_at.up.sql) 增加可空确认时间。新模式使用独立数据库和密钥，无需推断旧账号的授权状态。

### `credentials`

| 字段 | 类型 | 含义 |
|---|---|---|
| id | uuid | 不可替代的引用 |
| owner_id | text | 可信身份边界提供的所有者，Infra 按来源与主体隔离 |
| device_id | uuid | BrowserSource 的历史列名 |
| platform | text | 媒体站点 |
| encrypted_cookie | bytea | 现有受保护的站点访问材料，禁止作为查询字段 |
| status | text | active、invalid、revoked |
| updated_at | timestamptz | 最近变更时间，终止授权也会更新 |
| confirmed_at | timestamptz，可空 | 仅在确认事务内由数据库写入一次，事务提交后可见。旧记录缺失时显示“时间未知” |
| intent_id | uuid，可空 | 成功确认的意图，支持回执查询 |
| account_ref | text，可空 | 本次核验的站点账号引用 |
| purposes | text[]，可空 | 已确认的允许操作，包含是否允许评论采集 |
| expires_at | timestamptz，可空 | 本次许可截止时刻 |

#### 约束与索引

主键 id。保留 `credentials_owner(owner_id, platform)` 与 [active 部分唯一索引](../../../../../crawler_proxy/migrations/000003_owner_scoped_sources.up.sql) `(owner_id, device_id, platform)`。非空 intent_id 已有唯一索引，Infra 授权要求全部新增字段有效，禁止依据缺失值放行。历史 devices 和 pairing_codes 不参与授权。无跨服务外键。

### `account_authorizations`（Infra）

| 字段 | 类型 | 含义 |
|---|---|---|
| owner_id | text | 授权所有者 |
| device_id | uuid | 来源 |
| platform | text | 站点 |
| pending_intent_id | uuid，可空 | 当前可确认的意图 |
| confirm_before | timestamptz，可空 | 意图截止时间，独立于许可期限 |
| pending_purposes | text[]，可空 | 本次待确认用途 |
| pending_expires_at | timestamptz，可空 | 本次待确认许可的期限 |

#### 约束与索引

主键 `(owner_id, device_id, platform)`，首次插入处理并发冲突后锁行。四个待确认字段同时存在或同时为空。非空意图 ID 唯一，确认期限不能晚于许可期限。有效凭据由 credentials 的部分唯一索引定位。确认时必须提供与意图绑定、可由服务验证的账号与用户同意证明，具体协议另审。不得仅凭意图 ID 创建授权。

## 能力详细说明

1. **旧模式同步。** [旧 HTTP 契约](../../../../../idl/crawler_proxy/credential.proto)保留。local 固定为 local，media_agent 使用已核验 User.id。缺少来源时沿用 CLI 的默认 UUID。同来源同站点的有效记录原地更新，撤销后同步另建。旧密文关联的所有者、来源、站点保持不变。Infra 禁止此入口。
2. **逐站授权。** 用户选择来源、站点、账号、用途与期限。锁定当前授权，检查意图、确认时限和核验材料。重授时终止旧引用并插入新记录，清空意图。回执丢失按所有者和已消费意图查原记录，内容不一致拒绝。
3. **列表与撤销。** 管理视图包含本人状态。任务选择器只返回有效且用途匹配的脱敏账号和引用。按所有者与原 ID 撤销，重复操作不改变后续授权，越权与不存在均为 404。
4. **失效。** 到期立即停止使用，不等定时处理完成。只接受指向确切原引用的失效证据，晚到状态不得停用新账号。与主动撤销共用停止流程。
5. **执行核验。** 受理只核验元数据，执行前重新检查 Owner、指定 ID、平台、用途、账号与期限。失效或用途不符拒绝，不回退到账号池。只有执行适配器可获得本次所需材料，日志、模型、任务参数和结果中均禁止包含。

6. **定向状态查询。** Infra 校验用户、浏览器、工作区与本次操作权限，转发原始业务报文。Crawler 入口验签并比对请求体摘要后，再校验站点、意图和凭据引用。[查询服务](../../../../../crawler_proxy/biz/service/credential/site.go) 使用[定向仓储](../../../../../crawler_proxy/biz/dal/repo/credential/site.go)，按本人、签名浏览器和请求内站点过滤，在只读一致快照中查询。按各站点显式返回可核实的状态或未知，缺项不能推断为未授权。无权访问与不存在的具体回执统一隐藏。仅读取所需元数据，不返回凭据材料、证明、原始账号、其他来源的历史或总数。查询不创建或消费意图，不触发站点访问、同步、续期或任务变更。

## 关联关系

- 依赖的 Domain：无。入口提供已核验主体。
- 被依赖的 Domain：[crawl_job](../0002-crawl_job/crawl_job.md) 仅保存凭据 ID。
- 参与的 Workflow：[逐站授权](../../workflow/0004-authorize/authorize.md)、[采集执行](../../workflow/0001-collect/collect.md)、[CookieBridge 站点授权与回执](../../../../../../../github/media_infra/docs/ddd/workflow/0003-site-authorization/site-authorization.md)。
- [术语](../../CONTEXT.md)：Owner、BrowserSource、SiteAccount、AccountAuthorization、AuthorizationReceipt、SiteAuthorizationStatus、Credential。
