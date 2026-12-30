---
name: crawl_job
description: 管理个人采集意图、任务状态与采集结果
dependencies: [credential]
related_workflow: [collect, authorize, infra-access]
---

## 一句话职责

保存一次获准采集的目标、凭据引用、进展、完成情况和可追溯的结果。

## 边界

### 做什么

受理任务、领取、取消、终态提交、重启恢复与按所有者查询。结果按任务归属，不跨用户去重。

### 不做什么

不判断站点授权的有效性，不定义站点协议，不维护商品主档、素材库或人物研究结论。

## 能力清单

| 能力 | 说明 | 对外接口/函数 |
|---|---|---|
| 提交 | 返回受理回执 | `SubmitJob`，Infra 内部支持 `submit_crawl_jobs` 和每项 `request_key` |
| 任务读取 | 列表、状态与恢复受理回执 | `ListJobs`、`GetJob`，Infra 另有按键查询 `get_crawl_submission` |
| 领取、收尾与恢复 | 内部队列与结果提交 | `Claim`、`Finish`、`Recover` |
| 取消 | 指定任务或失效凭据下的活动任务 | `CancelJob`，Infra 另有 `cancel_crawl_jobs`，按引用停止归授权与执行协作 |
| 结果读取 | 按任务授权并分页 | `ListResults` |

### ServiceSpec v2 的只读范围

以上是服务具备的能力。[本次声明](../../../../spec/0001_crawler_proxy/0006_infra.md#service-v2)只选择以下读模型。运行请求经[接入流程](../../workflow/0005-infra-access/infra-access.md)到达，不能依据看见工具或面板就认定个人数据可见。

| 读模型 | 实际操作与来源 | 约束 |
|---|---|---|
| CrawlCapability | `list_crawl_capabilities`，Agent 和面板 | 仅返回支持的平台、操作和执行器就绪情况。关闭执行时 `ready=false` 仍是一条成功的能力查询，无账号、任务或结果 |
| 任务列表、任务详情 | `list_crawl_jobs`、`get_crawl_jobs`，仅面板 | 按签名浏览者过滤，包括总数、分页及每个批量 ID。跨所有者与不存在的任务同样处理 |
| 任务结果 | `list_crawl_results`，仅面板 | 先核对任务所有者再分页。按允许字段投影，保留不完整标记和终态，不回传内部诊断或站点材料 |

能力说明是即时读模型，无独立持久化。任务归个人所有，查询时始终以已核验的面板浏览者为准。工作区和浏览器各自变化时不复制任务。跨工作区访问本人数据仍要在目的工作区重新准入。切换账号、关闭面板或解除绑定不提交任务状态变化。`bridge` 不查询任务，`app` 不在声明中。提交、回执恢复、取消与真实站点执行均未通过此次声明开放。

## 聚合与不变量

| 聚合根 | 包含对象 | 一致性边界 | 核心不变量 |
|---|---|---|---|
| CrawlJob | 目标与参数值对象、状态、结果项 JobResult 与商品观察 ProductObservation | 一次任务的状态变化，完成时原子提交结果 | 所有者、目标、账号引用不可更换。终态不可覆盖，结果不脱离任务独立修改 |

| 当前状态 | 允许转换 | 条件 |
|---|---|---|
| queued | running、cancelled | 条件领取或排队时取消 |
| running | succeeded、failed、cancelling、interrupted | 正常完成、失败、请求停止或执行中断 |
| cancelling | cancelled、interrupted | 收尾确认或因重启无法确认停止结果 |
| succeeded、failed、cancelled、interrupted | 无 | 重复取消返回当前状态。重新采集须创建新任务 |

partial 只在非成功且存在已保存结果项时为真。成功表示指定范围内的本次操作完成，不证明某作者的全部内容均已采集。

## 领域事件

无。已提交的任务状态可供查询，进程退出本身不能对外宣告任务完成。

## 数据模型

对应[迁移 000004](../../../../../crawler_proxy/migrations/000004_jobs.up.sql)。拟增字段用于 Infra 重试，旧任务不补造请求键。

### `jobs`

| 字段 | 类型 | 含义 |
|---|---|---|
| id | uuid | 任务主键 |
| owner_id | text | 所有者 |
| credential_id | uuid | 受理时确定的凭据引用 |
| platform | text | 站点 |
| operation | text | search 或 detail |
| params | jsonb | 无秘密的结构化参数 |
| status | text | 当前任务状态 |
| error_code | text | 安全错误码，默认空串 |
| partial | boolean | 是否保留部分结果 |
| created_at | timestamptz | 受理时间 |
| finished_at | timestamptz，可空 | 终态时间 |
| request_key | text，可空，拟增 | Infra 入口要求提供，按所有者隔离 |

#### 约束与索引

主键 id，状态取值见状态表。保留 `jobs_owner_created(owner_id, created_at DESC)` 和 queued 部分索引 `jobs_queue(created_at)`。Infra 拟对非空键建立唯一索引 `(owner_id, request_key)`，按凭据停止任务使用 `(owner_id, credential_id)` 活动任务索引。凭据仅保存 ID，不与外部用户或工作区建外键。

### `job_results`

| 字段 | 类型 | 含义 |
|---|---|---|
| job_id | uuid | 所属任务 |
| item_index | integer | 任务内稳定序号 |
| kind | text | 内容、评论或商品观察等来源类型 |
| payload | jsonb | 该项的结构化观察 |

#### 约束与索引

主键 `(job_id, item_index)`，聚合内外键 `job_id → jobs.id`。检查点恢复不在本次模型中。任务私有输出文件不作为公开资源。

## 能力详细说明

1. **提交。** [现有 IDL](../../../../../idl/crawler_proxy/job.proto)接受平台、操作、credential_id 和 params。search 需要关键词，detail 需要目标列表。受理后返回 202 和 job_id。Infra 同一请求键对照原凭据、站点、操作和规范化参数，等价时复用，不等价时冲突。保留回执至少覆盖任务存续期和允许重试窗口。
2. **查询。** 按当前操作范围与 Owner 过滤后再分页、计数。越权任务与不存在统一 404。批量查询逐项判断，按输入顺序返回。
3. **执行。** 最早的 queued 任务条件领取。只有活动任务可以提交输出，锁行后按当前状态判定终态，结果与完成时间一起提交。单实例启动恢复不能用于多个活跃副本。
4. **取消。** 排队直接终止。运行中先记录停止请求，直到进程收尾才确认取消。授权撤销只影响该所有者和该凭据引用的活动任务，不删除历史结果。
5. **结果。** 先验证任务归属，再按 item_index 分页。Infra 对外按允许字段投影，屏蔽凭据和诊断。抖音详情出现明确无商品观察时返回空商品集，缺失观察表示未采到，解析失败不能伪装为空。保留全部商品，缺价为 null，零价保持零，单位未知不换算。

## 关联关系

- 依赖的 Domain：[credential](../0001-credential/credential.md)，经流程协调，仅引用 ID。
- 被依赖的 Domain：无。
- 参与的 Workflow：[采集执行](../../workflow/0001-collect/collect.md)、[授权停止](../../workflow/0004-authorize/authorize.md)。
- [术语](../../CONTEXT.md)：Owner、CrawlJob、JobResult、ProductObservation。
