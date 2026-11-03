# media-harness 开发工具

本仓库采用 `media_harness` Go module 前缀，在 go.work 中维护 harness、hertz_gen、hertz_infra 和各服务。proxy 和 new_server 使用同一份最小启动模板、Proto 配置与 Hertz 创建入口。

## 工具链

验证版本：Go 1.26.3、GNU make 4.4.1、protoc 30.2、hz v0.9.8、protoc-gen-go v1.36.5、protoc-gen-openapi v0.7.0。工具需在 PATH 中。

```bash
go install github.com/cloudwego/hertz/cmd/hz@v0.9.8
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.5
go install github.com/google/gnostic/cmd/protoc-gen-openapi@v0.7.0
```

make/protoc 用系统包或对应官方发行包安装。hz v0.9.7 的客户端模板不兼容 Go 1.26 vet，使用以上固定版本；不手改生成代码。

## 统一入口（仓库根）

```bash
make generate          # config + HTTP DTO/router/client + OpenAPI
make generation-check  # 重复生成必须无差异
make check             # 格式、harness 测试、所有 workspace 服务/公共模块测试与构建、架构检查
```

hook 可选启用：`git config core.hooksPath harness`。hook 执行根 `make check`，不重写或自动暂存文件。生成检查需要生成工具，可在变更 IDL 后单独运行。

## 生成服务

```bash
go run ./harness/tools/new_server/main.go -check another_service another-service 8021
go run ./harness/tools/new_server/main.go another_service another-service 8021
```

已有目录会拒绝覆盖。工具先检查环境，再生成 health IDL、DTO、Hertz 路由与入口，套用最小模板，更新 go.work、整理依赖并构建，最后生成客户端及 OpenAPI。当前 crawler_proxy 的启动模板与该生成器一致。

服务最初只含 health；数据库、业务聚合、认证和工作流按实际用例增加。不要在模板加入未使用的治理开关、空仓库接口或空领域包。

## 规则与范围

配置统一通过 `idl/config/config.proto → hertz_gen/config → hertz_infra/config.Load`，后者只在启动边界校验一次。`hertz_infra/serverhertz.New` 使用已校验配置创建服务。当前 local 监听回环，集成模式在身份协议完成前拒绝启动。

架构检查在各服务内执行；共享 DTO/infra 的跨模块依赖、handler 对具体 DAL 的依赖也纳入检查。handler 可调用 service/workflow，禁止直接 import repo、GORM 或 database/sql。

原工程 agent_* 测试、备份清理工具及 new_ui 仍是未适配资产，保留但不接入默认检查；harness 自身用显式包清单测试，服务及公共运行模块用 `go test ./...`。不运行原工程运维工具。
