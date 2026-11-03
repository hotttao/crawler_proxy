# crawler_proxy 框架

独立 Go/Hertz 服务，源码位于当前 workspace。默认 local 模式，监听 `127.0.0.1:8020`，不需要 media_agent 登录。当前只有 IDL 生成的 `/health` 路由；业务功能等待框架 review。

```bash
# 仓库根：
make check
make generate
make generation-check
cd crawler_proxy
go run .
curl http://127.0.0.1:8020/health
```

配置源：`idl/config/config.proto`；生成类型：`hertz_gen/config`；部署配置：`conf/local.yaml`。通过 `SERVER_ADDR` 和 `DEPLOYMENT_MODE` 覆盖 YAML 中的默认值，也可 `go run . -config <文件>`。配置只在共享 config.Load 边界校验，main 仅装配。media_agent 模式在身份集成完成前拒绝启动。

服务 API 的唯一源为 `idl/crawler_proxy/*.proto`。根 Makefile 生成 model、router、client 和 `swagger/openapi.yaml`；允许填充 handler 函数体，不修改生成 router/model/client。

后续用例按 harness 分层进入 domain、service、workflow、dal，不提前创建空包。Python 执行侧保留在 script 下；hz 创建的 bootstrap.sh 只是服务构建入口，不是采集 worker。
