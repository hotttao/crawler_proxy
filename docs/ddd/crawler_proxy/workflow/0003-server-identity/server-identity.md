---
name: server-identity
description: 通过既有 media_agent 验证调用用户并限定个人采集凭据
domains: [credential]
participants: [caller, proxy, media_agent]
---

## 触发与结果
所有 /v1 服务器请求在入口验证一次身份，成功后传递可信 Owner；HTTP handler 将 Owner 传给原 service。local 固定 Owner 不变。

## 时间线
```mermaid
sequenceDiagram
 participant U as 用户/扩展
 participant P as proxy 身份边界
 participant A as media_agent 网关
 participant S as credential service
 participant D as proxy PostgreSQL
 U->>P: 请求与用户会话或个人 Token
 P->>A: GET /api/auth/me（只转发一种凭证）
 A-->>P: 业务 User.id / 401
 alt 有效用户
 P->>S: 可信 Owner + Command
 S->>D: 单聚合事务，按 Owner 操作
 D-->>U: 元数据/撤销结果
 else 无效/服务故障
 P-->>U: 401 / 503；不进入用例
 end
```
外部身份调用在数据库事务之前，不持有业务事务。失败不回退 local、不缓存旧身份；重试由客户端显式发起。普通跨站网页拒绝，扩展可进行需要认证的上传。身份 ID 不从客户端参数或浏览器标识获取。

## 幂等与状态
身份查询无持久业务状态，无领域事件。凭据同步与撤销状态由 credential 聚合维护，索引使用 Owner/浏览器/平台。
