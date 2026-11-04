---
name: credential
description: 维护个人采集凭据的归属、密文和状态
dependencies: []
related_workflow: [collect]
---

## 一句话职责
拥有个人采集凭据的归属、来源与有效性事实。

## 边界
local 为单人部署，所有上传归固定 local；不认证设备、不提供多用户隔离。集成模式尚未启用，未来 Owner 来源必须由可信身份边界确定。平台协议由内核负责。

## 能力清单
| 能力 | 说明 | 对外接口/函数 |
|---|---|---|
| 同步 | 按浏览器来源和平台保存密文 | PUT /v1/credentials/{platform} |
| 查询 | 读取所有者的元数据 | GET /v1/credentials |
| 撤销 | 撤销凭据引用 | DELETE /v1/credentials/{id} |

## 聚合与不变量
| 聚合根 | 包含对象 | 一致性边界 | 核心不变量 |
|---|---|---|---|
| Credential | 密文、平台、来源、状态 | 单次同步或撤销 | Owner 不由请求体指定；撤销引用不复用 |
浏览器标识为公开来源标签，不决定归属或权限。所有浏览器在 local 模式都属于同一人。停止自动上传通过扩展开关完成，撤销不阻止之后重新同步。

## 领域事件
无。

## 数据模型
### credentials
| 字段 | 类型 | 含义 |
|---|---|---|
| id | uuid | 主键 |
| owner_id | text | 所有者，本地固定 local |
| device_id | uuid | 历史列名，现为 browser_id 来源标签 |
| platform | text | 平台 |
| encrypted_cookie | bytea | AES-GCM 密文 |
| status | text | active/invalid/revoked |
| updated_at | timestamptz | 更新时间 |
唯一索引为 active 状态的 (device_id,platform)，列表按 owner_id 过滤。运行模型不再依赖设备身份表或配对码表；历史表和数据保留。保留物理列名与已有 AAD 保证旧密文可读。

## 能力详细说明
同步：HTTP 边界校验平台、Cookie 和可选 browser_id。未提供来源时使用固定 CLI 来源 UUID。service 在事务中保存随机 nonce 的加密结果；同来源平台 active 记录更新，否则创建新引用。
查询：只返回元数据，不返回 Cookie 原文、密文或密钥。撤销：按 Owner/ID 更新状态；重复撤销成功，其他 Owner 资源404。上传与撤销均属单聚合用例，不创建空 workflow。

## 关联关系
collect 按凭据引用加载个人数据（待实现）；与 Owner、Credential、BrowserSource 术语一致。

服务器部署：Owner 来自 media_agent /api/auth/me 的 User.id，凭据唯一范围为 Owner + BrowserSource + Platform。浏览器来源在不同 Owner 下可重复。
