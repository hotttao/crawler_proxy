# ui_crawler

使用本仓库 `harness/tools/new_ui` 从 media_agent 的 ui_example 生成，沿用 L0/L1/L2/L3 分层。独立运行验收后，再接 agent_platform plugin；目前不包含 plugin 注册或部署。

```bash
# 仓库根，仅初始化时运行一次：
go run ./harness/tools/new_ui --template /home/tao/code/github/media_agent/ui_example ui_crawler

cd ui_crawler
yarn install --frozen-lockfile
cp .env.example .env
# 在 .env 中填写 MEDIA_AGENT_API_TOKEN（个人 Token，api.access 权限）
yarn dev
```

打开 http://127.0.0.1:8022 。修改 .env 后重启前端服务。Token 仅由本地 Node 服务注入固定代理请求；页面没有 Token 输入框，Token 不进入前端产物。Vite 只监听回环地址；此个人 Token 模式不能用作多人 plugin 的共享身份。

- /api/auth/me：本机 media_agent 的身份验证，返回业务 User。
- /crawler-api/v1/*：代理到 crawler_proxy。需先运行 `go run . -config conf/server.yaml`，public_origin 默认指向8022。
- MEDIA_AGENT_DIAL_ADDRESS：为本机 .local 域名提供实际连接地址，同时保留网关需要的 Host；正常 DNS 部署时留空。

页面提供任务列表、新建表单、取消操作和结果视图，已接入真实任务 API。运行中每两秒刷新任务状态。抓取需要当前用户的平台凭据；local 的凭据不会自动转给 media_agent 用户。执行环境与签名服务启动方式见 [部署说明](../deploy/README.md)。独立模式验收后再接入 plugin。

media_agent 认证不需要浏览器扩展。媒体平台 Cookie 属于另一套抓取凭据，可通过 API 或可选 CookieBridge 提供，不能用 media_agent Token 代替。

```bash
yarn build
yarn dep-check
yarn test
```
