# media-harness 开发工具

本目录服务于当前独立仓库，Go module 前缀为 `media_harness`，不是 media_agent workspace 的成员。当前阶段只适配 harness，尚未创建 crawler_proxy、IDL 或共享运行基础设施。

## 当前可运行检查

需要 Go 1.26.3 和 GNU make，在仓库根运行：

```bash
make -C harness check
# 不依赖 make 的同等测试命令：
cd harness
go test ./tools/new_server ./tools/archcheck ./tools/deadcheck ./tools/gormgen
```

`check` 包含格式、测试、编译，只检查适用于当前仓库的工具。保留的 agent_*、备份、清理脚本是原工程资产，仍依赖原 media_agent，未接入本仓库默认检查；`new_ui` 依赖不存在的 ui_example，暂未启用。不要在本仓库运行这些运维脚本或把 `go test ./...` 当作当前门禁。

可选 hook：`git config core.hooksPath harness`。hook 不修改文件、不自动暂存、不联网安装 latest 工具。

## 服务生成器

```bash
# 仓库根运行；.go 文件入口不要求先创建根 go.mod/go.work。
go run ./harness/tools/new_server/main.go -check crawler_proxy crawler-proxy 8020
# 依赖准备完成、方案 review 后才执行实际生成：
go run ./harness/tools/new_server/main.go crawler_proxy crawler-proxy 8020
```

`-check` 仅检查，缺少依赖时列出缺项，非零退出。正常生成也先执行同样检查，避免写到一半才发现 workspace 尚未初始化。

下一阶段需要在当前仓库提供：

- `go.work`：本仓库模块列表。
- 根 `Makefile` 的 `hz-model`，以及 `idl/api.proto`、`idl/google/api/annotations.proto`。
- `hertz_gen`：module `media_harness/hertz_gen`，包含由配置 IDL 生成的 `config/config.pb.go`。
- `hertz_infra`：module `media_harness/hertz_infra`，提供规范中的 `config` 和 `serverhertz`；其所需依赖需一并装配。
- Go、make、hz、protoc 工具链。

本轮没有为满足这些依赖而生成服务或搬入完整 media_agent。生成器不再修改 media-cli，不访问其他 checkout；服务只引用本仓库共享模块。生成的默认配置回环监听、数据库及可选治理关闭；容器绑定宿主回环地址，无外部 env_file 和宿主数据库依赖。

生成范围：健康 IDL → hz model → hz new → 配置/启动/DAL 模板 → go.work → tidy/build。路由生成文件由 hz 管理，生成器不覆盖 router_gen.go（首次由 hz new 生成，后续接口变更使用 hz update）。新建服务默认不创建业务表、Wire 空集合或无逻辑的领域空包。

## 架构检查

有服务后，在服务 module 内运行 `go run ../harness/tools/archcheck/main.go`。检查当前模块的层级与同层依赖；当前仓库共享的 hertz_gen/hertz_infra 即使不在 `go list ./...` 内也受边界限制。module 取当前目录，不再要求 Git 根存在 go.mod。

[`contributing/architecture.md`](contributing/architecture.md)、[`contributing/idl.md`](contributing/idl.md)、[`contributing/config.md`](contributing/config.md) 的分层和 IDL-first 规则继续适用；其中原工程示例里的 `media_agent` 前缀在本仓库使用 `media_harness`。原工程专用运行命令不自动成为当前工程依赖。
