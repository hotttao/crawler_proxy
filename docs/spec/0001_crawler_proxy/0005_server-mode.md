# 服务器模式

local 继续本地数据库保存，不同步远程。media_agent 模式通过 /api/auth/me 获取业务 User.id，不信任 X-User-ID 或 body.owner_id。Authorization 存在时只转发它，没有时才转发 Cookie。无身份401，身份服务故障503，不回退 local。

管理端是独立 ui_crawler（127.0.0.1:8022），Token由用户配置在其.env。Node服务端代理注入个人Token；浏览器没有Token输入框，Go服务只提供API。此配置仅用于个人本机独立验收，多人plugin阶段使用真实用户会话，禁止固定Token替代所有用户。

服务器API测试端口8021，默认public_origin=http://127.0.0.1:8022，允许可选扩展上传凭据。凭据数据库和随机加密密钥与local实例分离。唯一索引为owner_id+device_id+platform（active），不同用户即使使用相同browser_id也不会互相覆盖。

本机media_agent入口为http://mini-001.local:18080。Go不支持当前系统mDNS，因此联调使用identity.dial_address=127.0.0.1:18080，HTTP Host仍保留mini-001.local；正常DNS部署留空即可。MEDIA_AGENT_DIAL_ADDRESS只指定连接地址，不改变信任的身份服务。

已验证：匿名/无效Token经真实media_agent返回401；真实PostgreSQL中的两用户隔离由测试身份替身覆盖。已按用户授权为指定账号申请个人api.access Token并写入.env，真实身份、proxy Owner与凭据读取已验证通过。任务执行API尚未实现，不宣称完成真实任务验收。
