---
name: crawl_job
description: 管理个人采集意图、执行状态和结果
dependencies: []
related_workflow: [collect]
---

## 一句话职责
拥有任务状态、采集记录和检查点归属。

## 边界
### 做什么
创建、查询、取消、完成任务，返回采集结果。
### 不做什么
不管理商品主档、不决定平台登录身份；内核负责平台协议。

## 能力清单
| 能力 | 说明 | 对外接口/函数 |
|---|---|---|
| 创建 | 持久化任务 | POST /v1/jobs |
| 查询 | 本人任务/结果 | GET /v1/jobs/{id} |
| 取消 | 排队取消或执行终止 | POST /v1/jobs/{id}/cancel |
| 完成 | 接收 worker 输出 | 内部 workflow / Repo.Finish |

## 聚合与不变量
| 聚合根 | 包含对象 | 一致性边界 | 核心不变量 |
|---|---|---|---|
| CrawlJob | 状态、结果引用 | 单次状态变更与结果提交 | Owner 不变、终态不可覆盖 |
ProductObservation 是结果值对象，无独立聚合。状态转换见 collect workflow。结果归属任务，不因相同视频 ID 跨用户去重。

## 领域事件
无。

## 数据模型
### jobs
| 字段 | 类型 | 含义 |
|---|---|---|
| id | uuid | 主键 |
| owner_id | text | 所有者 |
| credential_id | uuid | 凭据引用 |
| platform / operation | text | 平台与操作 |
| params | json | 无凭据请求参数 |
| status | text | queued/running/cancelling/succeeded/failed/cancelled/interrupted |
| error_code | text nullable | 结构化错误 |
| partial | bool | 是否仅部分成功 |
| created_at / finished_at | timestamp | 时间 |
### results
| 字段 | 类型 | 含义 |
|---|---|---|
| job_id / item_index | uuid / int | 联合主键 |
| kind | text | content/comment/creator/product |
| payload | json | 标准结构及平台字段 |
### checkpoints
| 字段 | 类型 | 含义 |
|---|---|---|
| id / job_id | uuid | 主键及任务引用 |
| artifact_path | text | 服务端生成的私有路径 |
#### 约束与索引
jobs(owner_id, created_at)、jobs(status, created_at) 索引。结果、检查点通过所属任务过滤；客户端不能提供任意文件路径。

## 能力详细说明
提交入口解析类型化参数；workflow 做凭据授权后创建任务。所有读写按 Owner 和 ID 查询。详情不包含 Cookie 或原始内核日志。无商品为 succeeded + products=[]；详情不可用或解析失败为明确错误，不伪装成无商品。价格缺失为 null，原始零值保留，单位未知时不转换。

## 关联关系
仅以 credential_id 引用 credential，无同层 import。collect 协调跨领域行为。术语为 CrawlJob、ProductObservation。


## 当前落地范围（2026-11-04）
已建表 jobs、job_results（迁移000004），检查点表与商品记录尚未落地。job_results.kind 当前为原平台内容/评论表名，payload 为原始记录 JSON；HTTP 以 payload_json 字符串传输。终态和结果在同一事务保存，取消优先于晚到的成功完成，非成功且有记录时 partial=true。已验证 A/B 用户查询与取消隔离、部分结果保留和重启恢复。

## 商品采集记录迁移（2026-11-05）
抖音详情采集同时保存 ProductObservation，附属于任务及视频，kind=douyin_products。字段含 aweme_id、has_product、products、observed_at；每个商品保留 product_id/promotion_id、标题、图片URI/URL、四级分类和原始价格。价格缺失为null，零值保留；未知单位不换算。没有商品返回空列表；格式异常让任务失败，不能伪装为空。原始详情在Pro模型转换前提取，任务SQLite和最终job_results保存，不新增独立商品主档或跨用户去重。
