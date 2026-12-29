# crawler_proxy 实现规格
状态：设计基线；默认本地部署。范围跨 proxy、Pro、浏览器扩展和 media_agent 接入。

## 部署与身份
DEPLOYMENT_MODE=local|media_agent，默认 local。local 固定 owner_id=local，不调用 media_agent；默认仅监听 127.0.0.1。认证来源在部署时固定，集成模式身份验证失败绝不回退 local。local 不支持不受信任多人共享网络；跨机器访问须显式配置部署入口，不默认为公网匿名服务。
集成模式通过 media_agent 现有身份边界取得验证后的 user_id。实现前核对签发者、接收方、签名/有效期及代理用户语义；不得信任裸 X-User-ID，也不能拿 workspace 或服务账号替代个人。当前已核对 /api/auth/me，使用业务 User.id，配置及验证见 [服务器模式](0005_server-mode.md)。

## 技术选型与分层
proxy 使用 Go + Hertz，采集适配脚本使用 Python。架构依据 media_agent/harness/contributing/architecture.md、idl.md、config.md。Python 是复用 Pro 的执行依赖，不是 Web 层的语言约束。
新增服务位于当前仓库 crawler_proxy/，不加入 media_agent workspace。遵循当前 harness/ 的 Go/Hertz 分层规范；业务 API 的生成代码及配置后续在本仓库维护，不依赖兄弟 media_agent checkout 或其 go.work。所需公共 Go 模块须明确版本化依赖，不能以开发机绝对路径 replace。Pro 路径在部署时配置。media_agent 经版本化 HTTP 协议调用；新服务功能验收并切换调用入口后停用旧 media_crawler，迁移完成前保留回退入口。

目录映射：
- idl/crawler_proxy/*.proto：HTTP 契约，包含 api.* 与 google.api.http 双注解。
- internal/hertz_gen/model/crawler_proxy、internal/hertz_gen/crawler_proxy：生成 DTO/client，禁止手工修改。
- crawler_proxy/biz/{handler,router,middleware,domain,service,policy,workflow,dal,shared}：按 harness 分层；不创建无实际逻辑的空包。
- crawler_proxy/biz/workflow/collect/：串行调度与采集编排；进程启动、等待和退出处理位于 crawler_proxy/biz/shared/engine/，不建立单实现的通用执行框架。
- crawler_proxy/biz/dal/{model,repo} 与 migrations/：GORM 持久化、SQL-first golang-migrate；使用 GORM Gen 时按迁移重新生成 query。
- crawler_proxy/script/：薄 Python 适配入口、商品解析及对应测试；不包含用户管理、Web 框架或 proxy 数据库访问。
- crawler_proxy/main.go：装配；统一由 internal/hertz_infra/config.Load 加载 conf/local.yaml，经生成 Config 类型完成启动校验，再由 internal/hertz_infra/serverhertz 创建 Hertz。

handler 只做绑定、Command 转换与响应映射；领域对象无 JSON/ORM tag；service 不依赖生成 DTO、具体 DAL 或其他 service。跨领域和外部副作用归 workflow；只有 DAL 访问数据库。外部 media_agent client 按 biz/shared/client 规则装配。一次性逻辑内联，不预建 Provider 注册框架。

Go/Python 进程协议采用单次 stdin JSON 输入和私有结果文件输出，无额外监听端口、RPC 或 Python 常驻服务。输入包含 protocol_version=1、job_id、platform、operation、params、Cookie 及任务目录；Cookie 仅存在管道与执行内存。输出包含 protocol_version、status、items、partial、error_code；Go 在接收边界解析一次。日志走 stderr，与结果分离。非零退出或缺失结果文件标记 engine_error，绝不从 stdout 文本猜测成功。

## 存储
首版统一 PostgreSQL；local 部署通过 Compose 启动独立数据库，无需 media_agent 登录或其数据库。使用 GORM 和 golang-migrate 的版本化 SQL 迁移，不使用 AutoMigrate。暂不支持 SQLite，避免双数据库适配。credentials、jobs、results、checkpoints 字段定义见下述完整约束：
- credentials：id UUID PK，owner_id text，device_id UUID（历史物理列名，现为 browser_id），platform text，encrypted_cookie bytes，status active/invalid/revoked，updated_at UTC；同来源平台最多一个 active 引用。
- jobs：id UUID PK，owner_id，credential_id，platform，operation，params JSON，status，error_code nullable，partial bool，created_at/finished_at；索引 owner_id+created_at、status+created_at。
- results：job_id+item_index PK，kind，payload JSON；checkpoints：id PK，job_id，artifact_path。
凭据加密密钥 local 首次生成并存放权限 0600 的本地密钥文件；集成部署从配置加载。任何模式不得明文持久化 Cookie。JSON 参数、响应和日志不得含 Cookie。数据库查询按 owner_id 定位资源；结果/检查点关联任务归属，不跨用户共享去重。

## API 契约
所有路由前缀 /v1。外部数据仅在 HTTP/WS/worker 结果边界解析一次，内部使用 Command/领域类型。归属检查是业务授权而非重复格式校验。
| 方法与路径 | 输入 | 输出 |
|---|---|---|
| GET /capabilities | 无 | 实际平台操作组合及产品解析支持 |
| PUT /credentials/{platform} | cookie、可选 browser_id | 凭据元数据，无原文 |
| GET /credentials | Owner | 本人凭据 ID、平台、设备、状态 |
| DELETE /credentials/{id} | 本人凭据 | 204 |
| POST /jobs | platform、operation、credential_id、params | 202 {job_id,status} |
| GET /jobs | limit 默认20 最大100、offset | 本人列表 |
| GET /jobs/{id} | 本人 ID | 状态、partial、error_code |
| GET /jobs/{id}/results | 分页 | items、total |
| GET /jobs/{id}/export | format=json/csv | 本人结果下载 |
| POST /jobs/{id}/cancel | 无 | 当前状态 |
| GET /health | 无 | 健康状态，无凭据/连接详情 |
params 包括 keywords、urls、comments、sub_comments、max_items、start_page、checkpoint_id、hot_search_max_items、hot_search_per_item_count。依操作校验必填；未知组合返回 unsupported_operation。客户端不能指定账号来源、内部 URL、数据库或路径。
错误响应 {code,message,request_id}：401 身份缺失，404 资源不属于本人或不存在，422 参数/操作无效，409 凭据状态不可用，503 依赖不可用。worker 错误归为 credential_invalid、platform_unavailable、parse_error、engine_error；禁止原样暴露异常 Cookie。

## 本地凭据流程
local 固定归属为 local，不登录、不配对、不验证设备令牌。扩展保存本机地址后直接同步；browser_id 只是来源标签。所有浏览器属于同一个人；普通跨站网页禁止调用，扩展 Origin 仅允许上传。media_agent 模式已接入 /api/auth/me；身份校验失败不回退 local。

## 执行与最小改动
单实例 Go 服务、一个串行执行 worker，加一个串行调度循环扫描 jobs。任务进程按 job_id 建私有目录，环境使用白名单；不继承公共数据库账号配置。通过 stdin 管道传 Cookie，禁止命令行、环境变量、日志传递。worker 结束关闭管道并清理临时凭据；结果文件只含结构化采集数据，不混 stdout。
Pro 优先增加三个明确适配口：任务专属账号注入、输出目录/存储注入、原始视频详情获取。适配范围以探针结果为准，若需大规模修改，先更新设计再实现。禁止未知账号来源静默回退。独立进程不允许读取公共 Cookie 文件；运行环境只挂载代码和本任务数据，不挂载其他用户凭据目录。可信内核共享宿主运行不等于恶意代码隔离。
重启将 running/cancelling 标记 interrupted，queued 继续。没有自动任务级重试，无分布式租约。取消 queued 直接结束；running 先 cancelling，发 SIGTERM，默认5秒后 SIGKILL，退出后 cancelled。状态更新使用终态条件约束，晚到完成不得覆盖取消终态。检查点必须来自本人同平台同操作任务，路径由服务端生成。

## 商品能力
operation=video_products 仅抖音。输入视频 ID、完整链接或分享文本；提取并解析合法抖音分享跳转，限制跳转次数5，拒绝非平台域和私网目标，Cookie 不附加到任意分享跳转地址。复用 Pro 签名请求原始详情，移植 origin/dy-only 6b3c068 的 extractor 并遍历 extra 全部商品。输出 aweme_id、has_product、products[]，元素含 product_id、promotion_id、title、elastic_title、image_uri、四级 category、price_raw、price_unit nullable、observed_at。未知单位不换算；解析错误与无商品区别返回。不启动持久浏览器、不扫码、不调用旧 db_helper。

## 配置与验证
配置通过 idl/config/config.proto 定义当前使用的 app、server、deployment 配置结构，业务配置按需增加，经 make pb-config 生成，再由 conf/local.yaml 映射环境变量。部署模式启动时固定，不允许热切换。local 关闭 Consul 注册/发现、远端配置和外部遥测依赖。配置项包括 DEPLOYMENT_MODE、HOST、PORT、DATABASE_URL、DATA_DIR、COOKIE_KEY_FILE/COOKIE_KEY、PRO_ENGINE_PATH、PRO_PYTHON_PATH、SIGN_SERVER_URL、JOB_TIMEOUT_SECONDS（默认600）、TERMINATE_GRACE_SECONDS（默认5）、允许的 Origin；集成身份配置在协议核对后确定。
代码实现验收必须包含 A/B Cookie 隔离、local 无登录运行、模式不回退、免配对上传、撤销、排队重启、取消、分享输入和多商品/空价格。使用假平台响应测试隔离，不把真实 Cookie 写 fixture。逐平台操作探针形成能力清单。Go 运行 gofmt、go test ./...、make arch-check 及 IDL/Swagger 生成检查；Python 适配脚本运行针对性 pytest 与静态检查，不再建立第二套 Web 服务分层检查。

## 仓库与交付
当前目录作为 media-harness 父仓库，origin 为 git@gitee.com:media-ai/media-harness.git；已有七个 Git 仓库以 submodule 固定提交管理。新服务与 deploy、docs、harness 在父仓库维护。deploy/init.sh 统一 init/pull/push/status：init 恢复固定提交；pull 快进当前父分支并恢复对应子模块提交；push 先确保子模块提交可由远端取得，再推送父分支，不自动提交工作区。子模块升级是显式操作，不在初始化时追踪上游最新提交。所有代码修改前切至 proxy 分支，禁止强推。

## 框架检查点（2026-11-03）
已实现 go.work、配置 Proto/YAML 加载、IDL 生成的健康路由与客户端/OpenAPI、共享最小运行层，以及统一检查与重复生成检查。当前 local 与 media_agent 均可启动；Cookie 加密持久化、服务器身份边界已实现，任务与 Python worker 尚未接入。框架和新服务生成器使用同一套模板与共享模块。


## 任务接口实施进度（2026-11-04）
本节描述当前已落地范围；上文完整能力仍是后续设计目标。

- 已实现 search/detail、keywords/urls/max_items/comments，七个平台参数映射；真实平台验证目前仅尝试抖音，不能据此宣称全部平台可用。
- HTTP 契约见 idl/crawler_proxy/job.proto。结果为 kind（原表名）与 payload_json（JSON 字符串），前端只在接收边界解析。空列表/零总数可能因 protobuf 省略，前端默认 []/0。
- collect workflow 位于 biz/workflow/collect，进程适配在 biz/shared/engine；无需额外空 service 层。任务与结果由 PostgreSQL 持久化。SQLite 仅作为原内核任务专属输出，不是 proxy 的第二种数据库后端。
- stdin 传入 platform/operation/keywords/urls/max_items/comments/cookie；任务路径由进程参数指定。worker 退出后独立 exporter 读取已提交 SQLite 行，写入 results.json 的 kind/payload 数组。退出码与导出结果由 Go 转换为终态。当前内部协议不包含原设计的版本和检查点字段。
- 单实例串行运行，执行上限10分钟，取消宽限5秒。重启恢复、Owner 隔离和部分结果保留已实现；检查点、商品解析、撤销凭据自动取消运行任务尚未实现。撤销已阻止后续排队任务取得凭据。
- 原 Pro 源码无修改；在任务子进程内替换账号初始化，仅装入当前 Owner 的一个账号。没有可用账号即失败，不回退公共账号池。标准输出/错误不持久化，安全诊断仅保存异常类型与栈位置。

抖音 detail 输入在 Python 适配边界统一转换为视频 ID：支持纯 ID、完整视频链接、modal_id、短链接及分享文案；短链解析不携带 Cookie，仅访问 v.douyin.com，并从抖音域名的跳转地址提取 ID，不继续访问任意跳转站点。

## 抖音详情实测（2026-11-05）
已在外置 worker 迁移开源 MediaCrawler 的详情请求配套修复（含 380b426）：请求头包含 x-tt-argus 与当前账号的 uifid，详情参数 uifid 来自 UIFID/UIFID_TEMP，verifyFp/fp 来自同一账号的 s_v_web_id，在签名之前设置。不替换 Cookie、不修改 Pro 子模块、不切换其他账号。

真实服务器模式任务 639de4a7-77d8-4560-b1d8-cf9a84af7f49 已 succeeded，短链 XRUcmA03DIA 对应视频 7704183921949315514，保存一条 douyin_aweme 记录。此前403由配套修复漏迁移导致，不能归因为用户Cookie过期。原平台若改变请求要求，仍需更新适配。商品价格/分类迁移尚未完成。


## 商品迁移落地（2026-11-05）
已迁移 origin/dy-only 的 extractor 字段映射，通过 DouyinExtractor 模型转换入口取得原始 aweme_detail。现有 detail/search 返回视频时自动附带商品采集记录，不要求用户再选择独立 video_products 操作；原设计的该操作名目前不开放。

所有商品逐项解析；保存到任务SQLite的 proxy_product_observations（aweme_id/payload），exporter 输出 kind=douyin_products，经现有Owner隔离接口和 job_results 持久化。UI展示商品标题、图片、商品ID、挂车ID、四级分类和原始价格；缺失/零价格明确区分，无单位时不擅自除以100。旧任务无原始商品数据，不能补算，需重新采集。

真实视频7704183921949315514已返回商品3699788614662750424及图片、分类、原始价格990；商品图片HTTP200加载成功。此前文档标记商品未实现的内容为历史实施进度，当前以本节为准。

## 小红书搜索依赖修复（2026-11-05）
签名服务requirements的xhshow>=0.1.9会安装不兼容的0.2.0，其build_payload_array增加参数，导致现有签名调用返回500。部署新增script/sign-constraints.txt，按签名仓库uv.lock固定0.1.9，原仓库不修改。合成Cookie的GET/POST签名回归通过。重启签名服务后，真实任务ae44c58f-c597-486c-9914-996f3bbdd272以原关键词、max_items=20执行成功，结果接口返回20条xhs_note。
