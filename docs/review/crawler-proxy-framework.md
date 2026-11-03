# crawler_proxy 框架 review 修复

## 四项问题与结果

1. 生成器与实际服务统一：go.work 管理 harness、hertz_gen、hertz_infra、crawler_proxy；new_server 与 proxy 使用同一启动模板。IDL 通过真实 hz/protoc 工具生成路由、DTO、client 和 OpenAPI。
2. 配置统一：idl/config/config.proto → hertz_gen/config → conf/local.yaml → config.Load。仅入口校验一次；serverhertz.New 直接使用配置。没有第二套环境配置结构。
3. 检查补齐：handler 不能依赖具体 DAL、GORM 或 database/sql；允许调用 service。新增回归测试覆盖这条边界。
4. 统一门禁：根 make check 按 go.work 枚举公共模块和服务，执行格式、测试、构建、架构检查；hook 调用根入口。harness 历史资产继续按明确清单排除。

## 实际验证

- make generate、make check、make generation-check 通过，重复生成无差异。
- /tmp 隔离副本中，new_server 生成 probe_service，完成依赖整理、构建与 OpenAPI/client 生成；根检查自动覆盖新增服务并通过。
- 在隔离副本的新服务中注入未定义符号，根 make check 正确失败；随后删除临时错误。
- 真实服务从 YAML 加载 SERVER_ADDR=127.0.0.1:18029，GET /health 返回 {"status":"ok"}；服务已正常停止。
- hz 固定 v0.9.8，修复旧 v0.9.7 客户端模板与 Go 1.26 vet 不兼容的问题；未手改生成客户端。

当前只有健康接口，未进入凭据、任务和商品业务。工具版本与运行命令见 harness/README.md。全部改动留在 proxy 分支供 review。
