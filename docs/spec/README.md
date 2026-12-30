# 采集服务实现规格

| 服务 | 当前规格 | 状态 | 计划 |
|---|---|---|---|
| crawler_proxy | [Infra 接入、账号授权与任务执行](0001_crawler_proxy/0006_infra.md) | 2026-12-31 [v2 只读接入](0001_crawler_proxy/0006_infra.md#service-v2)已通过首次发布和存量迁入隔离验收。18000 既有发布记录对应 v1，写流程仅使用合成授权验证 | [分阶段开发与验收](../plan/0001_crawler_proxy/0004_infra.md) |

[领域边界](../ddd/crawler_proxy/BOUNDARY.md) · [计划索引](../plan/README.md)

## 历史基线

以下文档保留原部署和开发过程。旧接口以 [IDL](../../idl/crawler_proxy/) 和[迁移](../../crawler_proxy/migrations/)为准，旧自动同步和固定 Token 不适用于 Infra。

- crawler_proxy · [原工程](0001_crawler_proxy/0001_local-legacy.md) · [HTTP v1](0001_crawler_proxy/0002_http-v1.md) · [凭据](0001_crawler_proxy/0003_credentials.md) · [本地管理](0001_crawler_proxy/0004_local-ui.md) · [media_agent 模式](0001_crawler_proxy/0005_server-mode.md)
- ui_crawler · [独立页面](0002_ui_crawler/0001_standalone.md)
