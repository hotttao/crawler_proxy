# Proxy 设计审查
状态：目标设计，待实现验证；仅修改文档。范围为 Pro Python、商品工具、CookieBridge 扩展及 media_agent 接入，不迁移其他同级产品。

## 结论
推荐新增 Go/Hertz proxy，使用 Python 薄适配脚本复用 Pro。修正此前方案：默认 local；单实例单 worker；不引入分布式队列、租约、Outbox、通用插件框架。未知概率的分布式竞争目前不值得实现，未来需要多副本时另行确认设计。

## 必须修正的发现
| 级别 | 证据 | 影响和处理 |
|---|---|---|
| 高 | Pro pkg/account_pool/pool.py 枚举 CookieBridge accounts | 必须改为注入任务专属账号，不读取全局池 |
| 高 | CookieBridge server/logic/ws_bridge.py 信任消息 client_id | 设备认证后固定归属，proxy 不信任原桥的客户端 ID |
| 高 | Pro 全局 config、共享存储和检查点 | 独立进程及任务目录；不继承公共数据库/账号配置 |
| 中 | Pro douyin/client.py get_video_by_id 返回简化模型 | 商品提取需要保留原始详情或增加显式扩展点 |
| 中 | 旧 Go runner 只在内存排队并收集 stdout | 新服务使用任务表排队、结果文件；重启将执行中任务标为 interrupted |
| 中 | 原商品 extractor 只取 extra 第一项 | 迁移时遍历全部商品，空值不默认为价格 0 |

进程隔离用于解决真实的全局配置冲突，不宣称是恶意代码沙箱。运行可信内核，使用清理后的环境和私有任务目录；不建立容器级逐任务沙箱。

## 能力覆盖矩阵
covered 指设计覆盖，并非已实现。以下按本次迁移范围归并全部已识别入口；其他同级产品保持其外部所有权。
| 原能力/来源 | 上下文 / Domain | 聚合或读模型 | Workflow | 状态 |
|---|---|---|---|---|
| Pro CLI 七平台 search/detail/creator/homefeed/hot_search | proxy / crawl_job | CrawlJob | collect | covered |
| CLI 评论/子评论、关键词/URL、热搜数量 | proxy / crawl_job | 参数 | collect | covered |
| 断点创建/恢复 | proxy / crawl_job | checkpoints | collect | covered |
| 商品工具 分享文本/跳转/商品字段/入库 | proxy / crawl_job | ProductObservation | collect | covered |
| CookieBridge WS 注册/上传/请求 Cookie | proxy / credential | DeviceBinding/Credential | 配对上传，见 spec | covered |
| cookies set/get/all、accounts/detail、status | proxy / credential | 本人凭据元数据 | spec | covered |
| CookieBridge ping、连接状态 | proxy 接入 | 健康读模型 | 无 | covered |
| 公共 Cookie 原文读取、任意账号回退 | proxy | 无 | 无 | deprecated-with-reason：违反个人使用要求 |
| Pro Excel/MySQL 公共账号池 | Pro | 原账号池 | 原 CLI | external-owner：Pro 独立 CLI 保留，proxy 禁用 |
| Pro DB/CSV/JSON 输出 | proxy / crawl_job | 结果与导出 | collect | covered |
| 签名、代理 IP、平台重试 | Pro/SignSrv | 原内核 | 原内核 | external-owner：由采集引擎适配层复用 |
| Go media_crawler HTTP/MCP 与旧小红书查询 | media_agent/media_crawler | 原服务 | 原流程 | deprecated-with-reason：新 proxy 接管采集调用后停用；旧历史数据保留及查询迁移需在切换前核对 |
| Downloader、Golang、ContentRemixAgent、PicTacticAgent | 各原项目 | 原数据 | 原流程 | external-owner：不在此次迁移范围 |

## 待实现前验证
逐平台的实际操作组合、存储扩展点须完成探针后形成能力表，不能把五种操作乘七个平台全部宣称支持。media_agent 可信用户身份传递协议须根据网关实际代码确定；在确认前禁止启用集成模式。商品价格单位需样例验证。以上有具体阻断实现的门禁，未伪造已验证契约。

## 技能门禁
术语、两 Domain、collect 及配对/上传/撤销写流程已覆盖；能力矩阵无 missing。初次建模不创建无内容的 change.md；当前决策易回退，不创建 ADR。文档按既定架构映射；运行适配模块作为独立执行侧，不侵入业务核心。

## 语言选型复审
此前将 Python 内核误当成 Python Web 服务的前提，约束过强。实际已有 media_agent/media_crawler/biz/service/crawl_job/runner.go 和 script/mcp_runner.py 证明 Go 调用 Python 的路径存在；这里只复用方式，不照搬旧实现的共享账号池与 stdout 解析。

| 方案 | 成本和收益 | 判断 |
|---|---|---|
| Python FastAPI + Python worker | 仍需进程隔离，新增一套 Web/ORM/配置体系 | 可行但不优先 |
| Go Hertz + Python 脚本 | 复用 harness；需维护小型进程数据契约与 Python 运行环境 | 推荐 |
| Go 重写 Pro 内核 | 大量平台协议、签名和采集逻辑迁移 | 不符合最小改动 |
| Go proxy + Python HTTP 服务 | 额外端口、认证和服务生命周期 | 当前无独立扩缩容需求，不采用 |

Go 不能消除 Python 运行依赖，但能统一业务服务架构。任务本来就需独立进程，语言边界仅增加显式 JSON 契约，不引入新的网络跳转。部署包包含 Go 二进制、Python 环境、Pro 和签名服务依赖。
本地模式只要求无需 media_agent 用户登录；首版统一 PostgreSQL，通过本地 Compose 提供，避免未经要求的 SQLite 双存储支持。源码在当前 media-harness 父仓库开发，遵循本地 harness，通过 HTTP 契约接入 media_agent；不加入其 workspace。
