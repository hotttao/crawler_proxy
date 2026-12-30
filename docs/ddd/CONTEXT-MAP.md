# 个人媒体采集的上下文地图

本仓库只部署一个业务服务 [crawler_proxy](crawler_proxy/BOUNDARY.md)，代码在 [Go 服务](../../crawler_proxy/)。[CLI](../../crawler-cli/)、[管理端](ui_design/README.md)和 Python 执行器分别是入口与执行组件。面向 Infra 的服务 ID 为 `media-crawler`。

| 调用方向 | 交付的事实 | 最终判断方 |
|---|---|---|
| Infra → 采集服务 | 通过校验的主体、调用来源和授权操作 | Infra 判断身份与服务使用资格，采集服务决定该主体能否操作具体账号和任务 |
| CookieBridge → Infra 对外入口 → 采集服务 | 用户逐站确认的账号与许可 | 站点确认账号，采集服务确认授权是否生效。Desktop 仅负责扩展加载和状态 |
| 采集服务 → 本地执行适配器 → MediaCrawlerPro | 单次任务、结果和故障 | 引擎报告观察，采集服务提交终态 |
| Media App → 获准的采集结果（后续场景） | 样本引用及完整性 | 应用决定研究采纳及证据，采集服务保留原始任务归属 |

## 一个服务的发布与使用

服务提供者用 [ServiceSpec v2](../../../../github/media_infra/docs/interface/service_spec.md) 发布一份公共声明。Infra 维护服务资格、版本、工作区与调用许可。采集端只解释自己收到的操作，对个人数据做最终授权。公共目录和不同调用来源共用一个 `media-crawler`，无需给站点、工作区或浏览器分别注册服务。

| 入口 | 代表谁 | 交给采集服务判断的事实 |
|---|---|---|
| Agent Gateway → MCP | 工作区所有者 | 仅查询公开采集能力，聊天参与者可能是其他人 |
| Infra Web → Control Plane → 管理 API | 面板当前浏览者 | 查询本人任务和结果。工作区只决定这次能否进入 |
| CookieBridge → Control Plane → 管理 API | 本人及本次证实的浏览器 | 查询所选站点的授权状态和精确回执 |
| 独立 App | 当前不接入 | 不从 AppSpec 绑定、托管角色或应用名推断有权访问某个个人账号 |

[迁入与调用时序](crawler_proxy/workflow/0005-infra-access/infra-access.md) · [完整声明和验收依据](../spec/0001_crawler_proxy/0006_infra.md#service-v2)

## 基线与目标

现有 local 和 [media_agent 身份路径](crawler_proxy/workflow/0003-server-identity/server-identity.md)继续独立使用。Infra 模式有[隔离验收](../plan/0001_crawler_proxy/0004_infra.md#acceptance)和 [18000 只读发布记录](../plan/0001_crawler_proxy/0004_infra.md#local-release)。该记录对应文件模式。[v2 首次接入与迁入](../plan/0001_crawler_proxy/0004_infra.md#service-v2)已通过隔离验收。目标平台须另核对当前版本和实际调用。上游依赖留在同级 [media_crawler](../../../media_crawler/README.md)。不共享用户表、跨库外键、平台登录凭据或公共账号池。

[需求](../../../../github/media_infra/docs/human/0022_crawler/0001_crawler.md) · [接入评审](../../../../github/media_infra/docs/spec/0020_media-crawler.md) · [本地启动与适配器验证](../../deploy/README.md)
