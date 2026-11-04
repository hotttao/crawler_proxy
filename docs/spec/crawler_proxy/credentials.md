# 本地个人凭据

local 单人部署无需登录、配对码或设备令牌。扩展填写服务地址并直接 PUT /v1/credentials/{platform}；body 为 cookie 和可选 browser_id，Owner 由 handler 固定为 local，不能从 body 覆盖。

browser_id 是公开来源 UUID，只用于区分同一用户的多个浏览器，不是授权凭证。CLI 可省略；服务使用固定来源 UUID。API 响应只含元数据。GET /v1/credentials 查询，DELETE /v1/credentials/{id} 撤销；撤销后再次同步新建引用。停止自动同步在扩展中关闭开关。

Cookie 使用 AES-256-GCM，AAD 为 owner_id + NUL + browser_id + NUL + platform；密钥为自动生成的32字节随机值，非字符串 local。密文为随机 nonce + ciphertext/tag。已有 device_id 物理列及旧值保留，升级不修改密文或 AAD。迁移2只解除设备外键，保留历史设备及配对码表和数据，运行代码不再使用它们。

数据库配置沿用 database/credential.key_file。未启用数据库时 API503；密钥缺失且已有数据时拒绝生成替代密钥。输入限64KiB，HTTP体128KiB，只在边界检查非空与换行；Cookie header 原样保存，不按分号拆分。普通跨站 Web Origin 被拒绝；Chrome/Edge extension Origin 仅可上传；管理页同源，本机 CLI 可无 Origin。集成模式仍拒绝启动，不把 local 当作多用户授权方案。
