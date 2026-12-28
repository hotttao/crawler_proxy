# crawler_proxy 开发工具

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

## 生成与目录

从根目录运行 `make idl crawler_proxy` 生成共享模型和客户端，`make hz-gen crawler_proxy` 同步更新路由与处理器。配置源为 `idl/config/config.proto`，生成配置在 `internal/hertz_gen/config`，读取和校验归 `internal/hertz_infra/config`。各服务只在 `biz/` 维护自己的业务，CLI 和服务共用生成的协议。

本仓库不维护项目模板和脚手架。生成处理器可通过 `MEDIA_INFRA_DIR` 指向已有 media_infra，默认查找 `../../github/media_infra` 的 `internal/templates/server/hertz.yaml`。没有该文件时使用 hz 自带布局。现有接口在两种环境下都能重复生成。新增处理器需检查未实现分支，不能返回虚假成功。

`contributing/` 中来自原项目的示例以本仓库实际模块为准。检查工具保留 archcheck、deadcheck、gormgen。根命令不运行其他项目的集成测试和运维脚本。
