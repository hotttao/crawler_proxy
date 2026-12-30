# 本地运行与试用

```bash
docker compose -f deploy/docker-compose/docker-compose.yml up -d --wait
cd crawler_proxy
go run .
```

API 地址为 http://127.0.0.1:8020，Go 服务不提供管理页面。独立管理端见 [ui_crawler](../ui_crawler/README.md)。默认 local 为单人模式，不需要登录、配对或令牌；所有 Cookie 固定归属 local。服务器模式使用 conf/server.yaml 接入 media_agent。

<a id="infra"></a>

## Infra 只读部署

使用 [infra.yaml](../crawler_proxy/conf/infra.yaml)，默认监听 `127.0.0.1:8023`。先在专用 PostgreSQL 库使用迁移工具按顺序应用 [000001 至 000007](../crawler_proxy/migrations/)。默认面板运行账户只需连接数据库、使用目标 schema 和对 `jobs`、`job_results` 的 SELECT 权限。不要复用 local 或 media_agent 的数据库、密钥或任务目录。每个数据库只接受同一签发者的用户标识。程序检查配置完整性，资源之间的隔离由部署方确认。

由运行环境注入以下配置，避免把生产值写入文件。

| 变量 | 约定 |
|---|---|
| `CRAWLER_INFRA_ISSUER` | 与签名中的 `iss` 完全相同。按 Infra 部署核实，文件策略指定签发者时取该值，否则取平台的 `WEB_PUBLIC_URL` |
| `CRAWLER_INFRA_JWKS_URL` | 固定公钥集 URL。两项身份配置均要求 HTTPS，本机测试可用回环地址的 HTTP |
| `DATABASE_URL` | 专用库的只读连接串 |
| `COOKIE_KEY_FILE`、`CRAWLER_DATA` | 预留独立密钥文件和任务目录路径。只读模式不读写这两项资源 |
| `CRAWLER_INFRA_BRIDGE` | 默认 false。仅开放下述按已验证浏览器和站点限定的只读查询，关闭后拒绝仍在有效期内的 bridge 凭据 |
| `CRAWLER_INFRA_MANAGE` | 默认 false。显式启用后处理到期记录，并允许另行签名授权的撤销、取消命令 |
| `CRAWLER_INFRA_EXECUTE` | 默认 false。要求管理模式和受信任的站点核验方。当前发行版没有接通核验方，设为 true 时启动会报错 |

上述只读权限针对 [ServiceSpec v2](0001_platform/README.md) 默认面板。如另行批准授权查询，按需授予 `credentials` 元数据的读权限。管理模式另需 `account_authorizations`、`credentials` 和 `jobs` 的读、锁行和更新权限。勿对生产库执行 down。关闭执行前先停写、停止领取并核实在途任务，回退时保留授权和请求键。

使用已创建且无其他授权或角色继承的数据库登录角色。下例由专库的表所有者执行，将 psql 连接指向正确的 Crawler 专库，`crawler_reader` 替换为实际角色。使用 [reader.sql](0001_platform/reader.sql) 为默认面板授权时省略 `-v bridge=true`。启用扩展前先应用 000007，再加该参数补充元数据列。脚本只增加权限，省略该参数不会撤销以前的授权。

```bash
psql -X -1 -v ON_ERROR_STOP=1 -v reader=crawler_reader -v bridge=true -f deploy/0001_platform/reader.sql
```

扩展新增的列权限如下。无需读取账号原文、站点密文或申请写入权限。

```sql
GRANT SELECT (owner_id, device_id, platform, id, intent_id, status, purposes, expires_at, confirmed_at)
  ON credentials TO crawler_reader;
GRANT SELECT (owner_id, device_id, platform, pending_intent_id, confirm_before)
  ON account_authorizations TO crawler_reader;
```

CookieBridge 在 `X-Service-Operation` 指定本次操作，请求体沿用 `{"operation":"…","arguments":{…}}`。Infra 校验连接、工作区、服务和操作权限，将原始请求体转发到 `POST /v1/catalog`。Identity 签发的 `source=bridge` 凭据必须含本人、浏览器、绑定版本、唯一操作和 `body_sha256`。摘要为原始请求体 SHA-256 的 64 位小写十六进制值。禁止中途重编码 JSON。缺少摘要或修改一个字节都会被拒绝。

Crawler 在验签并核对摘要后解析业务请求，检查 `operation` 与凭据中的唯一操作一致。仅允许 `list_crawl_site_statuses` 和 `get_crawl_site_receipt`。前者传 1 至 7 个不重复站点组成的 `platforms`，后者传 `platform` 及 `intent_id` 或 `credential_id` 其一。查询不探测网站登录，不发起授权或任务。管理和执行开关保持关闭。回退时保留可空确认时间列。

从仓库根目录执行，`DEPLOYMENT_MODE` 若设置必须为 `infra`。

```bash
cd crawler_proxy
go run . -config conf/infra.yaml
```

[工作区接入](0001_platform/README.md)提供 MCP、面板和可选的扩展只读声明及隔离验收脚本。`GET /health` 只报告进程存活。面板调用 `GET /v1/me` 和 `POST /v1/catalog` 要求平台对具体方法、路径和操作签发的面板凭据，见[请求示例](../docs/spec/0001_crawler_proxy/0006_infra.md#p1)。不会自动迁移、恢复运行中任务、启动 Python 或连接站点。下文的扩展上传和采集步骤只适用于原部署。

## 浏览器扩展

1. Chrome 打开 chrome://extensions（Edge 为 edge://extensions），开启开发者模式。
2. 加载已解压的扩展程序，选择同级仓库的 `../media_crawler/MediaCrawlerPro-CookieBridge/extension`。已加载旧版时点击重新加载。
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

## 采集执行环境

以下命令从 crawler_proxy 仓库根执行。先在同级 media_crawler 仓库准备 Python 与 SignSrv 子模块，再用 uv 创建 Python 3.11 环境。

```bash
uv venv --python 3.11 data/engine-venv
uv pip install --python data/engine-venv/bin/python -r ../media_crawler/MediaCrawlerPro-Python/requirements.txt
uv venv --python 3.11 data/sign-venv
uv pip install --python data/sign-venv/bin/python -c crawler_proxy/script/sign-constraints.txt -r ../media_crawler/MediaCrawlerPro-SignSrv/requirements.txt
# 签名服务需要 PATH 中有 node，另开终端保持运行：
data/sign-venv/bin/python crawler_proxy/script/sign_service.py "${SIGN_SOURCE:-../media_crawler/MediaCrawlerPro-SignSrv}"
```

签名服务监听回环地址8989。安装必须带 sign-constraints.txt，当前 xhshow 按原签名仓库 uv.lock 固定为0.1.9；0.2改变了签名方法参数，旧调用会返回500。随后启动 proxy 和 ui_crawler。engine.python/source_dir/data_dir 配置相对 proxy 工作目录；可用 CRAWLER_PYTHON、CRAWLER_SOURCE、CRAWLER_DATA 覆盖，签名地址用 SIGN_SRV_HOST / SIGN_SRV_PORT。

POST /v1/jobs 接受 platform、operation（search/detail）、credential_id 和 params（keywords/urls/max_items/comments），返回202；GET /v1/jobs 与 /v1/jobs/{id} 查询，POST /v1/jobs/{id}/cancel 取消，GET /v1/jobs/{id}/results 查询结果。列表采用 limit/offset。

任务与最终结果存在本机 PostgreSQL。原内核先写 data/local-jobs/{job_id}/results.sqlite（服务器模式为 server-jobs），退出后适配器只导出当前平台内容/评论表，再由 Go 保存到 job_results。目录是任务私有的，不使用公共账号库，也不向远程同步。结果保留原平台字段；抖音商品观察随详情保存；检查点恢复尚未实现。

每个服务实例串行执行任务，最长10分钟；取消终止子进程并保留已提交结果。重启将未完成执行标记 interrupted，不自动重跑。error.json 仅记录异常类型及代码位置，不记录异常消息、请求或 Cookie。

验证适配器（使用真实内核账号池/SQLite，平台请求替换为确定性测试）：

```bash
data/engine-venv/bin/python crawler_proxy/script/test_worker.py
```

签名依赖回归检查（使用合成Cookie，不请求媒体平台）：

```bash
data/sign-venv/bin/python crawler_proxy/script/tests_sign/test_sign.py
```

此检查同时执行小红书登录GET签名与关键词搜索POST签名；签名服务健康接口返回200不代表业务签名方法兼容。
