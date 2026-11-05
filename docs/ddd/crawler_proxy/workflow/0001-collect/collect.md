---
name: collect
description: 将个人凭据用于个人采集任务并返回结果
participants: [caller, proxy, credential, crawl_job, worker, Pro]
domains: [credential, crawl_job]
---

## 一句话说明
用户提交任务，proxy 使用属于该用户的凭据运行 Pro，保存可查询结果。

## 触发与结果
| 项目 | 内容 |
|---|---|
| 触发 | 提交采集任务 |
| 前置条件 | 部署模式确定 Owner，平台支持请求操作，凭据属于 Owner |
| 成功 | 任务 succeeded，保存结构化结果 |
| 失败 | failed 或 interrupted，保留已采集结果及错误码 |

## 执行时间线
```mermaid
sequenceDiagram
 participant U as 调用者
 participant P as Go proxy workflow
 participant C as credential
 participant J as crawl_job
 participant W as Python 采集进程
 participant E as Pro/平台
 U->>P: 提交请求（入口解析与身份验证）
 P->>C: 查询 Owner 的指定凭据
 C-->>P: 凭据引用
 P->>J: T1：创建 queued 任务并提交
 P-->>U: 202 job_id
 P->>J: 单调度循环领取最早 queued，T2：running
 P->>C: 按已授权引用获取当前有效凭据
 P->>W: 启动独立进程，私有管道传入任务配置与 Cookie
 W->>E: 请求平台数据
 E-->>W: 内容/商品数据
 W-->>P: 专用结果文件及退出码
 P->>J: T3：保存结果、错误及终态并提交
```
步骤说明：T1 后客户端断开不取消任务。启动、平台访问均在数据库事务之外。执行时读取有效凭据是排队期间凭据可能撤销的业务检查，不是重复输入校验。worker 不拥有任务状态，结果由 crawl_job 决定是否接收。

## 状态与不变量
queued → running → succeeded/failed；queued → cancelled；running → cancelling → cancelled。服务重启将遗留 running/cancelling 标记 interrupted，queued 继续执行。终态不可覆盖；取消请求到达时若已终态则返回当前状态。部分数据保留并标注 partial，不能以数据非空判定成功。

## 关键参数
| 参数 | 产生方 | 使用方 | 语义 |
|---|---|---|---|
| owner_id | 身份边界 | workflow/repo | 所有者 |
| credential_id | 用户选择 | credential | 已绑定个人凭据 |
| job_id | proxy | worker/结果查询 | 一次任务身份 |

## 一致性边界
| 事务 | 原子事实 | 不包含 |
|---|---|---|
| T1 | queued 任务 | 启动进程 |
| T2 | running 状态 | 平台调用 |
| T3 | 结果和任务终态 | 外部平台请求 |
数据库任务表是首版持久队列；单实例单调度循环，无消息队列、Outbox、租约或分布式锁。

## 幂等、重试与补偿
提交每次创建新任务，首版不自动重试 POST。启动失败置 failed。平台重试沿用内核已有有限策略，禁止更换其他用户账号。服务重启不自动重跑执行中的任务；用户可创建新任务恢复，经归属校验使用原检查点。取消发送终止信号，等待可配置宽限后强制退出，不自动重新执行。

## 权限与失败
local 模式 Owner 固定为 local；media_agent 模式 Owner 来自验证后的用户身份，服务身份本身不代表用户。查询、取消、结果和检查点仓库按 owner_id 定位，其他用户资源返回 404。凭据撤销后拒绝新的执行，并请求取消相关正在运行任务；已经发出的平台请求无法收回。插件断线不撤销已保存的凭据。

## 结果事件
无跨服务领域事件；客户端轮询任务状态。

## Harness 映射
HTTP 入口映射 biz/handler；编排与进程管理映射 biz/workflow；业务状态由 biz/service 和 domain 维护；持久化归 biz/dal；Python script 仅适配内核，不访问 proxy 数据库。


## 当前实现与后续目标（2026-11-04）
实现入口为 `biz/workflow/collect`，任务事务位于 `biz/dal/repo/job`，外部进程位于 `biz/shared/engine`。提交/领取/完成、Owner 查询隔离、排队和运行取消、重启 interrupted 已实现。执行前再次授权凭据，Cookie 经 stdin 传入。当前超时10分钟、取消宽限5秒为固定值。

外置 worker 在原内核进程内注入唯一任务账号及独立 SQLite 输出；exporter 只导出该平台内容/评论表，Go 原子保存结果与终态。异常诊断不含异常消息和 Cookie。未实现上文的检查点恢复与撤销后自动取消运行任务；撤销会阻止排队任务执行时获取凭据。商品记录迁移仍属于后续能力。

商品观察随原始视频详情在模型转换前提取，提交到任务SQLite。worker终止后exporter与内容记录一起交给Go，在T3同一事务落入job_results和任务终态。格式损坏不会伪装为无商品，已提交的其他记录仍由原有partial规则保留。原始详情没有商品时保存has_product=false的观察记录；旧任务没有该记录表示未采集，不等于无商品。
