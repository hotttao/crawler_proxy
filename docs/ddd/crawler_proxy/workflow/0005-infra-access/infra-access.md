---
name: infra-access
description: 服务方将一份只读采集声明接入 Infra，用户从不同入口访问各自获准的范围。
participants: [publisher, administrator, identity, control_plane, agent_gateway, ui_crawler, CookieBridge, crawler_proxy]
domains: [ServiceRegistration, ServiceRevision, ServiceAccessPolicy, ServiceIdentity, AgentConfig, Plugin, credential, crawl_job]
---

# Media Crawler 的发布和三种只读调用

[接入评审与完整声明](../../../../spec/0001_crawler_proxy/0006_infra.md#service-v2) · [服务边界](../../BOUNDARY.md) · [平台接入标准](../../../../../../../github/media_infra/docs/interface/service_spec.md) · [发布事务](../../../../../../../github/media_infra/docs/ddd/workflow/0005-service-onboarding/service-onboarding.md)

## 一句话说明

发布者用一个 `media-crawler` 目录项交付 MCP、管理 API 和面板。用户选用后，Agent 查询公开能力，面板查询本人任务，已配对扩展查询本人在该浏览器下的站点授权。

## 触发与结果

| 项目 | 判定 |
|---|---|
| 触发 | 存量目录迁入、首次登记或升级，由发布者提交。运行时由三个入口分别发起 |
| 发布前置 | 目标 Infra 已支持 v2。服务已部署，固定签发者和 JWKS、专库、可达的独立来源及制品都已核实。确认该环境原有目录和已批准的实际范围 |
| 生效 | 平台 `current` 的版本及声明摘要对应目标，目录、插件和目标一致。各入口仍要独立通过实际调用验收 |
| 失败 | 候选不能替换当前事实。平台或采集服务无法核实权限时拒绝请求，不以旧授权或其他身份重发 |

## 执行时间线

### 一、迁入已有服务或首次发布

`I1`、`I2` 是 Identity 各自的本地提交。`C1`、`C2` 是 Control Plane 各自的本地提交。提供者使用通用 CLI 或 [Go 发布 SDK](../../../../../../../github/media_infra/pkg/server-sdk/service.go)。

```mermaid
sequenceDiagram
    actor A as 平台管理员
    participant P as Crawler 发布任务
    participant I as Identity
    participant C as Control Plane
    participant S as crawler_proxy
    A->>I: 查登记，缺失时 I1 登记原 ID 与提供者
    I-->>A: 首次返回专用发布凭证
    A->>P: 安全交付发布凭证
    A->>C: 以有权的用户会话核对目录与插件
    P->>C: 用服务发布凭证查询 current 与 pending
    P->>C: 预览同一声明和脚本
    C->>I: 核发布资格并比较授权
    C-->>P: 目标摘要、迁入标志、影响和缺口
    P->>C: 按基准提交完整输入和请求标识
    C->>C: C1 保存候选、确认依据和暂存制品
    opt 迁入或有新增权限
        A->>C: 按候选版号、摘要和策略修订确认
        C->>I: 如有增量，I2 提交该候选获批的范围
    end
    C->>I: 最终复核资格、代次和当前许可
    I-->>C: 核验结果
    alt 缺口未补齐或条件已变化
        C-->>P: 待审或冲突，当前目录和脚本保持原样
    else 条件满足
        C->>C: C2 重查基准与影响，核准归属并原子切换
        P->>C: 查询 current、目录与插件清单
        A->>C: 用获准的普通工作区分别验收
        C->>S: 管理请求携带本次签名
        S-->>C: 服务端判定后的查询结果
    end
```

1. 管理员用现有会话核对登记、目录、插件和调用范围。发布凭证只能访问本服务的发布协议。公开目录、插件清单由有权的用户查询，不能拿发布凭证登录管理页。已有登记沿用原归属，凭证丢失走轮换。
2. **无生效版本时先区分目录是否存在。** 存量同 ID 以 `base_version=0` 原样保留完整 MCP URL、参数、管理基址、面板和钩子，按实际用户范围恢复授权。`migration=true` 要管理员确认，即使缺口为空。全新环境无目录时不冒充迁入。已有 v2 则按 `current.version` 更新。无论哪种情形，看到别的待审意图都先停下核对。
3. **只接管可证明的独占制品。** 旧插件须启用、只拥有该面板，ID、版本、摘要、加载方式和实际字节一致。不能证明时保留原入口，先查明归属或找回制品。已确认共享的插件由管理员维护，只引用 `ui_panel`。不得按同一版本重新打包覆盖。
4. **只提交经核实的范围。** 已有只读面板先等价迁入。若该环境已有 Bridge 许可和读库能力，迁入时保留。发现正在使用的能力与部署前提不一致时先核实，不能静默从完整声明删掉。尚未具备时，先完成采集端准备，再以新完整版本增加两项查询。新环境具备前置条件时可以一次发布全部只读范围。
5. C2 在自己的事务中复核绑定快照、制品与来源，不持有跨库锁。审批期间旧入口继续按原策略运行。切换后用原有绑定和新会话各验一次，验收完才按归属清理旧许可，保留其他服务及其网络配置。平台切换不迁移个人数据。

### 二、同一工作区中三种主体

设甲拥有工作区，乙通过团队共享进入，浏览器 B 已与乙配对。这三个请求相互独立。

```mermaid
sequenceDiagram
    actor U as 访问者乙
    participant G as Agent Gateway
    participant C as Control Plane
    participant I as Identity
    participant S as crawler_proxy
    participant D as 采集专库
    participant E as CookieBridge B
    U->>G: 在甲的工作区请求查询采集能力
    G->>I: 核验工作负载、实际绑定、工作区所有者和操作范围
    I-->>G: 代表甲的 agent 身份及 MCP 网络许可
    G->>S: POST /mcp
    S-->>G: 只返回公开能力和执行器就绪情况
    U->>C: 面板携本人会话和工作区，分别请求 me 和 catalog
    C->>I: 每个请求重查浏览者、目标与对应方法和路径
    I-->>C: 代表乙的 panel 身份及管理网络许可
    C->>S: GET /v1/me 或 POST /v1/catalog
    opt 任务或结果查询
        S->>D: 按乙和任务引用限定查询
        D-->>S: 本人投影或不可见
    end
    S-->>C: 本次请求的身份提示或只读结果
    E->>C: 持钥证明选择普通工作区，另发带操作名的查询
    C->>I: 核验连接，复核工作区后申请本次操作与原始字节摘要的身份
    I-->>C: 代表乙及 B 的 bridge 身份及管理网络许可
    C->>S: POST /v1/catalog 转发原始字节
    S->>S: 验签、核对原始摘要和唯一操作
    S->>D: 同一只读快照按乙、B、站点及可选精确引用读取
    D-->>S: 截至查询时刻的许可与回执
    S-->>C: 脱敏摘要或明确失败
    C-->>E: 转发服务响应
```

- [Agent](../../../../../crawler_proxy/biz/handler/infra/mcp.go) 的 `initialize`、`tools/list` 和 `tools/call` 只服务于能力发现。即使额外签入某个读操作，也不能转入面板的个人查询。普通绑定与托管角色都遵守这一上限。
- [面板](../../../../../ui_crawler/src/domains/infra/lib/api.ts)先读身份。`GET /v1/me` 的操作集合只决定展示，`POST /v1/catalog` 用新凭据核实实际命令。切换用户、工作区或范围时清空旧视图，迟到结果不得覆盖新视图。
- [扩展](../../../../../../../github/media_infra/docs/ddd/workflow/0003-site-authorization/site-authorization.md)按本次请求使用普通工作区。浏览器连接、Infra 运行授权、站点登录与站点授权分别判断。查询不触发[授权写入](../0004-authorize/authorize.md)或[采集执行](../0001-collect/collect.md)。

## 状态与不变量

| 变化 | 不变量 |
|---|---|
| 提交、部分批准、等待复核 | `result` 是提交结果，`pending` 是候选，`current` 决定线上版本。等待不持有服务数据库事务 |
| 冻结或轮换发布凭证 | 既有运行许可独立。旧代次候选需要按最新资格重新提交 |
| [调整运行许可](../../../../../../../github/media_infra/docs/ddd/workflow/0006-service-access-management/service-access-management.md) | 只在已生效的声明中增减主体或网络，授权修订独立变化。纯撤权也清除对应候选增量。删除后重新引入的操作须重新核准 |
| 停用服务、停用插件、关闭 Bridge | 停用服务阻止新签发。声明仍选用面板时，插件停用也会影响 Bridge 的工作区准入。若只需停用扩展，单独收回两项 Bridge 许可。均不撤销站点授权 |
| 已发送查询或已签发凭据 | 不保证收回在途请求或已加载脚本。服务端关闭 Bridge 可拒绝剩余有效期内的扩展请求 |

## 关键参数与一致性边界

| 依据 | 产生方与使用方 | 范围 |
|---|---|---|
| 声明摘要、确认摘要、脚本 SHA-256 | 平台预览和发布任务 | 分别证明声明内容、接受的破坏性影响、实际脚本字节，不相互替代 |
| 生效版号、审批修订、凭证代次 | 控制面和 Identity | 对应不同并发条件。插件管理另有自己的修订 |
| 签名主体、来源、工作区、浏览器与操作 | Identity → [验签适配器](../../../../../crawler_proxy/biz/shared/infragrant/verify.go) | 固定签发者和公钥集，限定 ES256、`purpose=service`、唯一受众 `service:media-crawler`、时间窗口至多 60 秒、来源对应的代理及完整方法路径。策略修订按字符串记录 |
| 任务 ID、站点、回执引用 | 调用方 → 业务领域 | 只能过滤签名主体可见的集合。不能指定所有者或替换签名浏览器 |

平台提交之间没有分布式事务。运行读取不改变业务状态。任务列表、明细、结果是独立读取。扩展针对一次站点查询共用数据库时刻，精确回执和当前状态在同一快照取出。

## 幂等、重试与补偿

| 情况 | 处理 |
|---|---|
| 发布超时 | 先查状态，再以相同服务、请求 ID、声明、脚本及基准参数重试。历史回执不能恢复旧版。取消候选用待审版号和摘要撤回 |
| 批准已提交但切换中断 | 查询缺口、代次和确认状态。条件仍有效时由管理员复核切换，无需重新安装插件。权限被收回不得自动补授 |
| 破坏性修改 | 预览若返回 `confirm_digest`，影响为零也要确认。切换前的绑定集合变化会要求重新确认，即使数量未变。重新预览，换请求 ID，显式指定 `replace_version`。切换快照之后新增的绑定仍按固定 URL 核验 |
| 回退或换址 | 以当前版为基准重新提交保留的完整输入，重验权限和制品。换址后重新绑定。仅工具版会移除管理入口，不能作为面板的等价回退 |
| 用户断线或查询超时 | 用当前身份重新发起只读查询，扩展使用新的持钥证明。服务不可达或状态未知不得显示为无授权 |

## 权限与失败

未核实身份、工作区、地址或网络许可时不访问上游。采集端遇到签名或作用域不符、操作越权、资源归属错误时禁止返回数据。拒绝跨用户、跨浏览器或跨站点查询。无法核实回执时不推定已同步，不使用历史成功代替当前资格。

## 结果事件

无新增领域事件。平台回执、查看面板、扩展查询和公开能力均不创建站点授权、凭据或任务。
