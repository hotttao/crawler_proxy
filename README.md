# crawler_proxy

独立维护采集服务、管理端、CLI 和采集适配器。运行采集任务时读取同级 `../media_crawler/` 的上游项目。两个仓库独立提交，Go 工作区不依赖上游仓库或 Infra 工作区。

| 目录 | 职责 |
|---|---|
| [crawler_proxy](crawler_proxy/) | Go/Hertz 入口、业务分层、迁移和 Python 适配器 |
| [crawler-cli](crawler-cli/) / [ui_crawler](ui_crawler/) | 命令行和管理端 |
| [idl](idl/) | 业务与启动配置协议 |
| [internal](internal/) | 手写的 hertz_infra 和独立生成模块 hertz_gen |
| [harness](harness/) | 开发规范、架构检查与本地工具 |
| [deploy](deploy/) | IDL 生成规则、PostgreSQL Compose 与运行说明 |
| [docs](docs/ddd/CONTEXT-MAP.md) | 领域设计、[实现规格](docs/spec/0001_crawler_proxy/0006_infra.md) 和[开发计划](docs/plan/0001_crawler_proxy/0004_infra.md) |

## 本地验证

先按 [工具链](harness/README.md) 准备 Go。生成代码已提交，日常构建和测试无需模板、Python 内核或数据库。

```bash
make check
go run ./crawler-cli --help
# 修改 IDL 后按需生成
make idl crawler_proxy
make hz-gen crawler_proxy
make generate
make generation-check
```

[本地运行](deploy/README.md)从仓库根开始。服务工作目录为 `crawler_proxy/`，默认读取 `../../media_crawler/MediaCrawlerPro-Python`。使用其他目录时，把 `CRAWLER_SOURCE` 设为内核的绝对路径。签名服务独立启动。数据库卷沿用原 Compose 项目名。运行数据、密钥与虚拟环境位于本仓库忽略的 `data/`，管理端使用本地 `ui_crawler/.env`。

## Infra 工作区服务

在已发布服务的 Infra 平台，由普通工作区所有者进入「工作空间设置 → MCP」，启用「Media Crawler」并保存。Agent 可以回答「现在能采集什么」，个人任务在同名面板查看。「暂未开放采集」表示执行器关闭。见[18000 的 v1 发布记录](docs/plan/0001_crawler_proxy/0004_infra.md#local-release)。

按照[只读部署说明](deploy/README.md#infra)启动 `conf/infra.yaml`。用 [ServiceSpec v2 发布流程](deploy/0001_platform/README.md)准备一份完整制品并经平台审批。默认提供公开能力和当前浏览者的任务面板。准备好只读列权限并启用服务端开关后，`--bridge` 额外提供当前浏览器的站点授权状态与回执查询。全新接入和旧目录迁入均有[隔离验收](docs/plan/0001_crawler_proxy/0004_infra.md#service-v2)。

授权、任务提交和停止流程使用合成证明确认过。当前二进制不含可信站点核验方，无法签发真实授权或启动 Infra 采集。见[实现范围](docs/spec/0001_crawler_proxy/0006_infra.md#delivery)和[验收记录](docs/plan/0001_crawler_proxy/0004_infra.md#acceptance)。

## 仓库边界

保留原 `media-harness` 的代理相关历史（拆分点 `e5d020a`，筛选后提交 ID 变化）和 `media_harness` Go 命名空间。原父仓库继续管理上游子模块。这里不保存 MediaCrawlerPro 源码、项目模板或子模块指针。升级上游后按运行说明进行适配器回归。
