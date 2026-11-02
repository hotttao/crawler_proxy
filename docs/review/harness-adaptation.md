# Harness 当前仓库适配

本轮仅修改 harness；未创建 crawler_proxy、IDL、hertz_gen 或 hertz_infra，未修改子模块。代码位于父仓库 proxy 分支，等待用户 review 后继续框架建设。

## 改动

- harness module 及 new_server 模板统一使用 media_harness 前缀。
- new_server 取消 media-cli/conf 写入；本地 Compose 不再读取原工程 env 文件或连接其宿主数据库。
- 新增 -check；实际生成也先检查工具与 workspace 依赖，缺项时不生成半成品。
- 首次路由生成用 hz new，不覆盖其 router_gen.go；后续 IDL 更新保留 hz update。
- 默认回环监听，数据库/迁移及可选 CORS、pprof 关闭；不创建业务迁移、Wire 空集合或无逻辑的领域包。
- go.work 使用 go work use 更新，不依赖文本缩进和括号布局。
- archcheck 从当前服务获取 module；跨 module 的本仓库 DTO/infra 依赖也接受分层检查；补充 Domain 同层隔离。
- harness/Makefile 为当前可用工具提供明确的 check/test/build/fmt-check；hook 不再自动重写/暂存文件或拉取 latest 工具。
- 原工程专用测试和运维资产保留但不接入默认检查，具体范围见 harness/README.md。

## 验证

使用临时目录中的 Go 1.26.3：

```bash
cd harness
go test ./tools/new_server ./tools/archcheck ./tools/deadcheck ./tools/gormgen
go build ./tools/new_server ./tools/archcheck ./tools/deadcheck ./tools/gormgen
gofmt -l tools/new_server tools/archcheck tools/deadcheck tools/gormgen
```

全部通过；另通过 bash -n harness/pre-commit 与 git diff --check。
测试包括模板 Go 语法、保留生成路由文件、旧工程依赖排除、缺失前置条件不写文件、非法端口、无根 go.mod 的独立服务架构检查、共享 DTO 与同层 Domain 违规拒绝。

## 尚未验证的范围

本机未提供 make/hz/protoc，当前仓库也未提供共享运行模块；没有执行真实 hz 生成、生成服务编译或启动。模板语法检查不等于完整生成链验证。该验证属于 review 后的框架阶段，不在此轮提前实现运行模块。

## 后续边界

review 后才创建本仓库 go.work、IDL-first 生成入口与最小共享运行模块，并实际生成 crawler_proxy。届时才确定配置接口及本地部署装配，随后再审阅服务骨架。当前没有商品、Cookie、任务调度业务实现。
