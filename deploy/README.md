# 本地运行与试用

```bash
docker compose -f deploy/compose.yaml up -d --wait
cd crawler_proxy
go run .
```

API 地址为 http://127.0.0.1:8020，Go 服务不提供管理页面。独立管理端见 [ui_crawler](../ui_crawler/README.md)。默认 local 为单人模式，不需要登录、配对或令牌；所有 Cookie 固定归属 local。服务器模式使用 conf/server.yaml 接入 media_agent。

## 浏览器扩展

1. Chrome 打开 chrome://extensions（Edge 为 edge://extensions），开启开发者模式。
2. 加载已解压的扩展程序，选择本项目 MediaCrawlerPro-CookieBridge/extension。已加载旧版时点击重新加载。
3. 扩展中保留本机地址 http://127.0.0.1:8020，点击「保存并同步」。
4. 在同一浏览器登录平台，再手动同步；默认 Cookie 更新也会自动同步。可在扩展中关闭自动同步。

凭据 API 可读取同步元数据、撤销单条凭据。再次同步会创建新引用；浏览器来源标识仅用于区分同一人的不同浏览器，不授予权限。扩展不连接公共 CookieBridge，Cookie 不进入 popup、页面、日志或扩展存储。

## API

PUT /v1/credentials/{platform}，JSON body 为 `{"cookie":"name=value"}`，可选 browser_id 为公开 UUID。不提供 owner_id，服务固定为 local。GET /v1/credentials 查询；DELETE /v1/credentials/{id} 撤销。配对及设备授权接口已移除。

## 数据与密钥

专用 PostgreSQL 监听127.0.0.1:15439，DATABASE_URL 可覆盖地址。Cookie 加密密钥首次随机生成到 data/cookie.key（0600），不是字符串 local；数据库和密钥应一起备份。已有凭据但密钥丢失时启动失败，需恢复原密钥。

迁移2保留所有凭据密文和来源值，只解除设备外键，保留历史设备及配对码表和数据。原密文的 AAD 不变。集成测试在随机独立 schema 中验证此升级：

```bash
cd crawler_proxy
CRAWLER_TEST_DATABASE_URL=postgres://... go test -tags=e2e ./e2e -run TestCredentialLifecycle -count=1
```

当前可试凭据同步；视频和商品采集尚未接入。
