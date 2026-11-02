# 上下文地图
- [个人媒体采集](crawler_proxy/CONTEXT.md)：新增 crawler_proxy 限界上下文，拥有 credential、crawl_job 两个 Domain。
- media_agent 身份上下文：外部所有者，负责验证系统用户；proxy 引用其用户 ID，不复制用户数据库。
- Pro 采集引擎：外部技术依赖，负责平台协议与签名调用，不拥有 proxy 的用户授权规则。
- CookieBridge 扩展：外部采集端，向 proxy 提供当前浏览器的平台凭据。

proxy 经适配层调用 Pro；部署模式决定 Owner 来源，不改变任务与凭据的归属语义。
