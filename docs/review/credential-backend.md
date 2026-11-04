# 个人凭据后端实现

> 此文记录前一阶段实现；当前 local 已取消配对，最新行为以 [local-simplification.md](local-simplification.md) 为准。

本阶段完成 local 模式的设备配对、Cookie 上传、元数据查询与撤销。HTTP 契约来自 credential.proto，handlers 只做边界校验及响应映射；service 管理个人凭据事实；workflow 负责跨聚合事务；GORM/SQL 在 DAL；AES-GCM 密钥加载独立于领域模型。

## 可观察行为
- 配对码五分钟内单次使用；数据库仅存配对码、设备令牌的摘要。
- Cookie 只以 AES-256-GCM 密文保存，不从响应或元数据列表返回。
- 上传使用服务端验证出的设备和 Owner；请求体中的 Owner/设备 ID 无法覆盖归属。
- 设备令牌不能用于管理 API；local 管理接口拒绝跨站 Origin。
- 同一设备平台更新 active 凭据；撤销后再次上传创建新 ID；撤销设备同时撤销该设备凭据且令牌失效。
- 数据库已有凭据而密钥文件缺失时拒绝启动；数据库禁用时凭据接口503，健康接口可用。

## 已执行验证
- 根 make check 和 make generation-check 通过。
- 专用临时 PostgreSQL：迁移连续执行两次；配对重放/过期、无令牌上传、越权管理、跨 Owner 查询/撤销、Cookie 密文与 AAD、字段校验、重复上传、凭据及设备撤销均通过。
- 真实本机 HTTP：健康→创建码→配对→上传合成 Cookie→读取元数据通过。
- 服务重启后读取同一凭据并核对密钥摘要，持久化通过。
- 服务与临时数据库已关闭。测试只使用合成数据，不读取用户现有 Cookie 或 media_agent 数据库。

## 尚未实现
采集任务及撤销任务联动、商品解析、media_agent 身份接入。浏览器扩展 UI/自动上传已在后续补齐，见 local-ui.md。当前不同 Owner 的测试验证的是业务/仓库隔离，尚不是集成模式的多用户登录验收。
