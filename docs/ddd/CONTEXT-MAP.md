# 个人媒体采集的上下文地图

本仓库只部署一个业务服务 [crawler_proxy](crawler_proxy/BOUNDARY.md)，代码在 [Go 服务](../../crawler_proxy/)。[CLI](../../crawler-cli/)、[管理端](ui_design/README.md)和 Python 执行器分别是入口与执行组件。面向 Infra 的服务 ID 为 `media-crawler`。

| 调用方向 | 交付的事实 | 最终判断方 |
|---|---|---|
| Infra → 采集服务 | 通过校验的主体、调用来源和授权操作 | Infra 判断身份与服务使用资格，采集服务决定该主体能否操作具体账号和任务 |
| CookieBridge → Infra 对外入口 → 采集服务 | 用户逐站确认的账号与许可 | 站点确认账号，采集服务确认授权是否生效。Desktop 仅负责扩展加载和状态 |
| 采集服务 → 本地执行适配器 → MediaCrawlerPro | 单次任务、结果和故障 | 引擎报告观察，采集服务提交终态 |
| Media App → 获准的采集结果 | 样本引用及完整性 | 应用决定研究采纳及证据，采集服务保留原始任务归属 |

## 基线与目标

现有 local 和 [media_agent 身份路径](crawler_proxy/workflow/0003-server-identity/server-identity.md)继续独立使用。Infra 模式已通过[隔离平台验收](../plan/0001_crawler_proxy/0004_infra.md#acceptance)，未发布到生产。上游依赖留在同级 [media_crawler](../../../media_crawler/README.md)。不共享用户表、跨库外键、平台登录凭据或公共账号池。

[需求](../../../../github/media_infra/docs/human/0022_crawler/0001_crawler.md) · [接入评审](../../../../github/media_infra/docs/spec/0020_media-crawler.md) · [本地启动与适配器验证](../../deploy/README.md)
