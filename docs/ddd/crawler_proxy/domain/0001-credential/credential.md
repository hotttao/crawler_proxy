---
name: credential
description: 管理个人站点授权、凭据引用及使用资格
dependencies: []
related_workflow: [authorize, collect]
---

## 一句话职责

确定某个所有者在指定站点授权了哪个账号、允许的用途和期限，以及某次授权能否继续使用。

## 边界

### 做什么

核实所有者范围内的确认意图，管理凭据版本、失效、撤销和可用账号视图。Infra 部分为目标模型。

### 不做什么

系统登录由身份边界负责，站点身份由站点适配器核验。任务停止归 crawl_job。浏览器来源只作区分，不能证明所有权。

## 能力清单

| 能力 | 说明 | 对外接口/函数 |
|---|---|---|
| 旧模式同步 | 仅 local、media_agent | `UploadCredential` |
| 逐站授权 | 开始、确认、核对回执 | 待 IDL 定义 |
| 列表与撤销 | 本人元数据和指定引用 | `ListCredentials`、`RevokeCredential`，扩展字段待 IDL 定义 |
| 失效 | 到期或站点确认退出、换号 | 内部处理，待定义 |
| 执行核验 | 仅向获准的执行任务释放指定材料 | `ResolveForExecution`，用途与期限检查待扩充 |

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

## 领域事件

无对外事件。授权停止与任务停止标记由同库流程协调。

## 数据模型

[已实现迁移](../../../../../crawler_proxy/migrations/)与下列拟增字段分开。新模式使用独立数据库和密钥，无需推断旧账号的授权状态。

### `credentials`

| 字段 | 类型 | 含义 |
|---|---|---|
| id | uuid | 不可替代的引用 |
| owner_id | text | 可信身份边界提供的所有者，Infra 按来源与主体隔离 |
| device_id | uuid | BrowserSource 的历史列名 |
| platform | text | 媒体站点 |
| encrypted_cookie | bytea | 现有受保护的站点访问材料，禁止作为查询字段 |
| status | text | active、invalid、revoked |
| updated_at | timestamptz | 最近变更时间 |
| intent_id | uuid，拟增 | 成功确认的意图，支持回执查询 |
| account_ref | text，拟增 | 本次核验的站点账号引用 |
| purposes | text[]，拟增 | 已确认的允许操作，包含是否允许评论采集 |
| expires_at | timestamptz，拟增 | 本次许可截止时刻 |

#### 约束与索引

主键 id。保留 `credentials_owner(owner_id, platform)` 与 [active 部分唯一索引](../../../../../crawler_proxy/migrations/000003_owner_scoped_sources.up.sql) `(owner_id, device_id, platform)`。拟对非空 intent_id 唯一约束，Infra 授权要求全部新增字段有效，禁止依据缺失值放行。历史 devices 和 pairing_codes 不参与授权。无跨服务外键。

### `account_authorizations`（Infra 拟增）

| 字段 | 类型 | 含义 |
|---|---|---|
| owner_id | text | 授权所有者 |
| device_id | uuid | 来源 |
| platform | text | 站点 |
| pending_intent_id | uuid，可空 | 当前可确认的意图 |
| confirm_before | timestamptz，可空 | 意图截止时间，独立于许可期限 |

#### 约束与索引

主键 `(owner_id, device_id, platform)`，首次插入处理并发冲突后锁行。两个意图字段同时存在或同时为空。有效凭据由 credentials 的部分唯一索引定位。确认时必须提供与意图绑定、可由服务验证的账号与用户同意证明，具体协议另审。不得仅凭意图 ID 创建授权。

## 能力详细说明

1. **旧模式同步。** [旧 HTTP 契约](../../../../../idl/crawler_proxy/credential.proto)保留。local 固定为 local，media_agent 使用已核验 User.id。缺少来源时沿用 CLI 的默认 UUID。同来源同站点的有效记录原地更新，撤销后同步另建。旧密文关联的所有者、来源、站点保持不变。Infra 禁止此入口。
2. **逐站授权。** 用户选择来源、站点、账号、用途与期限。锁定当前授权，检查意图、确认时限和核验材料。重授时终止旧引用并插入新记录，清空意图。回执丢失按所有者和已消费意图查原记录，内容不一致拒绝。
3. **列表与撤销。** 管理视图包含本人状态。任务选择器只返回有效且用途匹配的脱敏账号和引用。按所有者与原 ID 撤销，重复操作不改变后续授权，越权与不存在均为 404。
4. **失效。** 到期立即停止使用，不等定时处理完成。只接受指向确切原引用的失效证据，晚到状态不得停用新账号。与主动撤销共用停止流程。
5. **执行核验。** 受理只核验元数据，执行前重新检查 Owner、指定 ID、平台、用途、账号与期限。失效或用途不符拒绝，不回退到账号池。只有执行适配器可获得本次所需材料，日志、模型、任务参数和结果中均禁止包含。

## 关联关系

- 依赖的 Domain：无。入口提供已核验主体。
- 被依赖的 Domain：[crawl_job](../0002-crawl_job/crawl_job.md) 仅保存凭据 ID。
- 参与的 Workflow：[逐站授权](../../workflow/0004-authorize/authorize.md)、[采集执行](../../workflow/0001-collect/collect.md)。
- [术语](../../CONTEXT.md)：Owner、BrowserSource、SiteAccount、AccountAuthorization、Credential。
