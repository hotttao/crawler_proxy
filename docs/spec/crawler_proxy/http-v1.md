# media_agent 与 crawler_proxy 的 HTTP 边界（待业务实现）

此文档固定与 media_agent 的集成边界，集成身份尚未启用。proxy 独立部署；media_agent 只调用 `/v1` 业务接口。旧 media_crawler 的 API/任务 ID 不复用。当前实现 `GET /health` 与 credential.proto 中的 local 凭据接口，详情见 credentials.md。

- 请求和响应使用 JSON；业务 API 按 `docs/spec/crawler-proxy.md` 的路径与字段演进，正式字段以本仓库 IDL 为准。
- local 模式只允许回环监听，owner 固定为 local，不需要 media_agent 登录。
- 集成模式必须取得经 media_agent 验证的个人 user_id；签发与验签格式尚待和其现有身份组件核对，在契约落实前服务拒绝该模式启动。
- 任务的 cookie 由 proxy 按 owner 加载，调用方不得在任务请求中传 Cookie 或 user_id；结果查询由 proxy 校验 owner。
- `/health` 不返回个人数据或凭据信息。

接入流程：先完成 proxy 业务接口和鉴权，再由 media_agent 新客户端调用；验证成功后切换旧 media_crawler 入口。切换前保持原路径可回退。
