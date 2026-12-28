# crawler_proxy 框架

独立 Go/Hertz 服务，源码位于当前 workspace。默认 local 模式，监听 `127.0.0.1:8020`，不需要 media_agent 登录。已提供健康、凭据、任务和结果接口，执行通过外置 Python 适配器复用 Pro 内核。

```bash
# 仓库根：
make check
make generate
make generation-check
cd crawler_proxy
go run .
curl http://127.0.0.1:8020/health
```

配置源：`idl/config/config.proto`；生成类型：`internal/hertz_gen/config`；部署配置：`conf/local.yaml`。通过 `SERVER_ADDR` 和 `DEPLOYMENT_MODE` 覆盖 YAML 中的默认值，也可 `go run . -config <文件>`。配置只在共享 config.Load 边界校验，main 仅装配。media_agent 模式要求配置身份服务地址和自身访问源。

服务 API 的唯一源为 `idl/crawler_proxy/*.proto`。根 Makefile 生成 model、router、client 和 `swagger/openapi.yaml`；允许填充 handler 函数体，不修改生成 router/model/client。

后续用例按 harness 分层进入 domain、service、workflow、dal，不提前创建空包。Python 执行侧保留在 script 下；hz 创建的 bootstrap.sh 只是服务构建入口，不是采集 worker。

## 本地直接同步

local 单人部署无需登录、配对码或设备令牌，凭据固定归 local。先按 [本地运行说明](../deploy/README.md) 启动专用数据库，在扩展中保存 API 地址并同步。管理端已迁移到独立 ui_crawler。Cookie 仍使用随机密钥加密；browser_id 是可选的公开来源标签。

API：PUT /v1/credentials/{platform}、GET /v1/credentials、DELETE /v1/credentials/{id}。配对和设备撤销接口已移除，停止自动上传通过扩展开关完成。

## 本机 media_agent 联调

```bash
cd crawler_proxy
go run . -config conf/server.yaml
```

API 地址 `http://127.0.0.1:8021`，管理页是 ui_crawler 的 `http://127.0.0.1:8022`。身份入口默认 `http://mini-001.local:18080/api/auth/me`，可用 MEDIA_AGENT_URL 覆盖。需预先创建独立数据库 crawler_proxy_server；使用同一 PostgreSQL 实例，Cookie 加密密钥为 data/server-cookie.key。

扩展重新加载后选择「服务器 · media_agent」，地址填写8021，若使用扩展可配置自己的个人 API Token（api.access 权限），保存并同步。管理端从 ui_crawler/.env 读取个人 Token，无网页 Token 输入框。当前联调扩展地址仍限本机 HTTP，远程 HTTPS 部署权限尚未接入。

服务器每次请求向 media_agent 校验身份，只使用返回的 User.id。未登录401、身份服务故障503，按用户隔离列表、上传和撤销。凭据、任务、取消及结果接口统一按用户隔离。

本机联调配置 MEDIA_AGENT_DIAL_ADDRESS=127.0.0.1:18080 绕过 Go 对 .local 的解析限制，HTTP Host 仍为 mini-001.local。部署到其他机器时将 identity.dial_address 留空即可使用正常 DNS。
