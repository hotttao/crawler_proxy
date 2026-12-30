# crawler_proxy 的业务边界

[上下文地图](../CONTEXT-MAP.md) · [术语](CONTEXT.md) · [工程分层](../../../harness/contributing/architecture.md)

**所有者在浏览器 A 授权抖音甲后，任务 J 只能使用此次授权。** A 里的小红书乙、浏览器 B 里的抖音丙和 A 后来登录的抖音丁都不能替代甲。判断 J 是否受理、是否还能执行、哪些结果可以交付，是本服务的职责。

| 领域 | 拥有的对象与事实 | 协作流程 |
|---|---|---|
| [credential](domain/0001-credential/credential.md) | 站点授权 AccountAuthorization、凭据 Credential、站点账号 SiteAccount 和来源 BrowserSource。决定授权范围、失效、撤销与重新授权。授权回执归该领域，站点授权状态为只读视图 | [逐站授权与停止使用](workflow/0004-authorize/authorize.md) |
| [crawl_job](domain/0002-crawl_job/crawl_job.md) | 采集任务 CrawlJob、结果项 JobResult、商品观察 ProductObservation。决定目标、执行状态与结果完整性 | [采集执行](workflow/0001-collect/collect.md) |

## ServiceSpec 接入的责任边界

[在线接入](workflow/0005-infra-access/infra-access.md)协调外部平台与本服务。`media-crawler` 是公共服务 ID，`media-crawler-web` 是面板插件。提供者 `crawler-provider` 负责发布声明和可信制品。服务进程只验签和执行业务，不持有发布凭证。部署工具可归档输入和回执，不能自行判定平台已切换。

| 决定 | 归属 | 本服务依赖的结果 |
|---|---|---|
| 谁可以发布、谁可以调用 | Infra Identity 的 ServiceRegistration、ServiceAccessPolicy、ServiceIdentity | 针对本次请求的已签名主体和允许操作 |
| 版本和脚本是否生效，工作区是否选用 | Infra Control Plane 的 ServiceRevision、Plugin、McpCatalogEntry 和 AgentConfig | 目标端点、工作区准入与制品分发。独占插件随服务声明交付 |
| 实际业务请求可以做什么 | 本服务的验签适配器、操作分派及两个业务领域 | 先核验来源与精确操作，再按本人和资源范围查询。只读和执行能力独立 |
| 哪个账号获准、哪些任务和结果属于本人 | credential、crawl_job | 核实站点授权与任务事实。平台不能替用户确认站点授权或重派任务 |

发布与运行是同一服务的不同流程。本地仅保留两个业务领域，不创建服务注册、平台用户、权限镜像或插件安装表。工作区解除绑定不会删除用户的凭据、历史回执或任务。扩展和面板都不得跨过 Infra 直连服务。

## 哪一方可以确认完成

- **授权**由服务持久化后生效。浏览器已登录、扩展已启用和服务已收到请求，均不足以显示授权成功。撤销提交即禁止新的凭据释放，已发出的外站请求不能撤回。
- **任务**在入库后才算受理。执行器退出后，服务还要识别取消、核验结果并提交终态。关闭页面、结束对话、禁用扩展均不等于取消任务。站点退出若未通知服务，无法承诺即时发现。
- **数据**归已核验的主体。面板按浏览者，Agent 按平台确认的代表关系判断。个人身份和托管身份分开。无法证明可以向共享会话披露的数据不返回给 Agent。列表、总数、按 ID 访问与写操作均检查范围。
- **外部对象**由各自系统维护。Infra 管服务注册、工作区配置和身份，站点管会话有效性，Media App 管研究样本与商品主档。采集服务不承接发布、改编、通用工作流或桌面浏览器调度。

## CookieBridge 展示边界

[跨服务流程](../../../../../github/media_infra/docs/ddd/workflow/0003-site-authorization/site-authorization.md)只向已核验的本人、本浏览器返回所选站点的授权摘要。Infra 负责身份、工作区与本次操作准入，按原字节转发请求和响应。Crawler 核对请求摘要、校验站点参数并生成安全摘要。授权可按浏览器跨工作区复用，工作区单独决定本次是否准入。弹窗中的站点登录观察归外部站点，执行器就绪由服务运行配置决定。采集服务不接收扩展自报的“已同步”布尔值，断连也不自动撤销许可。

## 实现边界

现有 [HTTP IDL](../../../idl/crawler_proxy/) 与 [迁移](../../../crawler_proxy/migrations/) 是已实现基线。Infra 入口、授权和任务已实现，开放范围与外部依赖见[交付边界](../../spec/0001_crawler_proxy/0006_infra.md#delivery)。旧环境按原协议运行，各自隔离数据和密钥。新模式不开放旧版自动上传入口，不按历史 Owner 字符串直接认领数据。

v2 只读目标包括公开能力、面板的本人任务查询及扩展的两项站点查询。扩展查询需先满足独立的部署条件。授权交付协议、站点可验证身份的取得方式、离线授权期限和结果保留期仍待评审。身份适配只依赖可信主体和操作权限，不在此定义 Infra 令牌格式。缺少必要证明时不启用对应能力。
