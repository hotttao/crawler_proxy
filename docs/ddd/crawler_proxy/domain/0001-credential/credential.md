---
name: credential
description: 维护个人采集凭据与设备归属
dependencies: []
related_workflow: [collect]
---

## 一句话职责
拥有设备绑定和个人采集凭据的归属与有效性事实。

## 边界
### 做什么
绑定设备、接收 Cookie、查询凭据元数据、撤销凭据。
### 不做什么
系统用户登录由 media_agent 负责；平台 Cookie 是否仍可访问由实际采集反馈。

## 能力清单
| 能力 | 说明 | 对外接口/函数 |
|---|---|---|
| 设备绑定 | 单次绑定码换设备令牌 | POST /v1/devices/pair |
| 更新凭据 | 已绑定设备上传平台 Cookie | PUT /v1/device/credentials/{platform} |
| 查询与撤销 | 仅本人元数据及撤销 | GET/DELETE /v1/credentials |

## 聚合与不变量
DeviceBinding 与 Credential 为独立聚合，跨聚合仅保存 ID。上传流程协调绑定与凭据；所有者不可通过请求体覆盖。撤销设备后禁止上传；更新已撤销凭据需创建新的有效凭据引用。
| 聚合根 | 包含对象 | 一致性边界 | 核心不变量 |
|---|---|---|---|
| DeviceBinding | 令牌摘要 | 设备绑定/撤销 | 单设备单 Owner |
| Credential | 平台、密文、状态 | 更新或撤销 | 所有者不变，禁止公共回退 |

## 领域事件
无；撤销后的任务取消由 workflow 显式协调。

## 数据模型
### devices
| 字段 | 类型 | 含义 |
|---|---|---|
| id | uuid | 设备 ID，主键 |
| owner_id | text | 外部用户引用或 local |
| token_hash | text | 设备令牌摘要 |
| status | text | active/revoked |
### credentials
| 字段 | 类型 | 含义 |
|---|---|---|
| id | uuid | 主键 |
| owner_id | text | 所有者 |
| device_id | uuid | 设备引用 |
| platform | text | 平台 |
| encrypted_cookie | bytes | 密文 |
| status | text | active/invalid/revoked |
| updated_at | timestamp | 更新时间 |
#### 约束与索引
凭据列表索引 (owner_id, platform)；同一设备平台最多一个 active 凭据。无跨服务外键。密钥由部署提供，不入数据库。

## 能力详细说明
配对：用户边界生成短时单次绑定码，扩展提交绑定码后生成设备令牌；原子消费绑定码并写设备。local 仅在本机入口发码，无系统登录。绑定码保存在数据库 pairing_codes(code_hash, owner_id, expires_at, consumed_at)，code_hash 唯一。
上传：设备认证边界验证令牌，将绑定的 Owner 传入流程；事务检查设备 active 并更新其平台凭据，明文不返回。Cookie 只校验大小、平台及格式，登录有效性不额外探测。
撤销：单事务更新状态，提交后 collect workflow 取消关联任务。上传失败可重发相同内容；不建立事件总线。

## 关联关系
依赖 Domain：无。被 collect 使用，凭据归属遵循 Owner、Credential、DeviceBinding 术语。
