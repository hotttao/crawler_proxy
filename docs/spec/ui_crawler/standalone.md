# ui_crawler 独立前端

使用当前harness/tools/new_ui，template参数读取media_agent/ui_example，在当前workspace生成ui_crawler，保持L0→L1→L2→L3依赖方向。认证HTTP协议和代理方式参考ui_workflow。

监听127.0.0.1:8022。配置.env：MEDIA_AGENT_URL、MEDIA_AGENT_DIAL_ADDRESS（本机绕过mDNS）、MEDIA_AGENT_API_TOKEN、CRAWLER_PROXY_URL。仅服务端读取无VITE_前缀的Token；不得通过HTML、JSON、构建产物或错误日志返回。代理只注册/api/auth/me及/crawler-api路径，Origin保留请求来源，后端配置server.public_origin为前端来源。API Token适用个人本地实例；多人平台接入使用真实用户会话。

foundation维护通用request、AuthProvider、Shell和i18n。domains/jobs维护任务DTO/API；domains/results维护结果DTO/API；pages/jobs提供列表、创建表单与取消，pages/results提供结果视图。App只装配路由与provider。采用zh-CN/en-US文案，路由/jobs、/jobs/new、/results?job_id=。

任务HTTP客户端遵循现有设计：GET/POST /v1/jobs，GET /v1/jobs/{id}，POST /v1/jobs/{id}/cancel，GET /v1/jobs/{id}/results，凭据GET /v1/credentials。执行端未实现时显示明确不可用提示，不能制造成功任务。业务契约最终以IDL落地核对，未接通不计入端到端验收。

第一阶段不部署agent_platform插件、不修改media_agent；不继续Go内嵌管理页，不要求网页填写Token。保留Cookie加密持久化API用于后续任务绑定。
