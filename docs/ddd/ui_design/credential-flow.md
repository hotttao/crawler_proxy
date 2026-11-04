# 可选的平台凭据同步

CookieBridge 仅用于取得媒体平台登录 Cookie，与 media_agent 的认证不同。local 模式保存到 local，服务器模式由服务端确认 Owner。扩展或直接 API 均可提供平台 Cookie，不作为 ui_crawler 登录前提。

旧的 Go 内嵌凭据页已移除，管理入口为 ui_crawler。扩展可暂停自动同步，Cookie 不进入 popup、页面、日志或扩展存储；只保存同步元数据与来源标识。
