# crawler-cli

参考 media_agent/media-cli 的 Cobra 命令树：cmd/crawler_proxy 按服务分组，cmd/client 组合共享 Hertz client，所有请求调用 internal/hertz_gen 的生成 client。独立 Go 模块由根 go.work 管理，无兄弟仓库依赖。

在仓库根构建、运行：

```bash
go build -o data/bin/crawler-cli ./crawler-cli
go run ./crawler-cli --help
go run ./crawler-cli crawler_proxy health get
go run ./crawler-cli crawler_proxy credential identity
go run ./crawler-cli crawler_proxy credential list
```

默认连接 http://127.0.0.1:8020（local 单人身份）。服务器模式：

```bash
export CRAWLER_HOST=http://127.0.0.1:8021
# 从自己的安全环境配置 CRAWLER_API_TOKEN，不把令牌写进命令参数。
go run ./crawler-cli crawler_proxy credential identity
```

`--host` 覆盖 CRAWLER_HOST；`--timeout` 默认30秒。CLI 不自动读取 ui_crawler/.env。服务器按该请求的 Token 校验 Owner；local 不需要 Token。API 地址应为8020/8021，8022是管理页面。

上传平台 Cookie（文件内容为 name=value; name=value 的完整Cookie请求头，或用 --cookie-file - 读取stdin）：

```bash
go run ./crawler-cli crawler_proxy credential upload --platform dy --cookie-file /private/cookie.txt
```

任务操作：

```bash
go run ./crawler-cli crawler_proxy job submit --platform dy --credential-id <UUID> --url 'https://v.douyin.com/XRUcmA03DIA/' --max-items 1
go run ./crawler-cli crawler_proxy job submit --platform xhs --operation search --credential-id <UUID> --keywords '合肥婚礼策划' --max-items 20
go run ./crawler-cli crawler_proxy job list --limit 20 --offset 0
go run ./crawler-cli crawler_proxy job get <JOB_ID>
go run ./crawler-cli crawler_proxy job cancel <JOB_ID>
go run ./crawler-cli crawler_proxy job results <JOB_ID> --limit 100 --offset 0
go run ./crawler-cli crawler_proxy credential revoke <CREDENTIAL_ID>
```

`--url` 可重复，单次也可传入完整分享文案；`--comments` 开启评论。服务端保持参数校验与归属校验，CLI只处理输入绑定和输出。成功stdout为JSON；失败非零退出、stderr输出错误，不自动重试提交或自动翻页。results 的 payload_json 保持API字符串协议，可用 jq '.items[].payload_json | fromjson' 提取商品等内容。

检查：根 make check 自动覆盖本模块；go test ./crawler-cli/... 使用HTTP测试服务验证真实生成client的请求、认证、错误和Cookie输入，不需要真实账号。

## 本机真实联调（2026-11-13）

已启动现有PostgreSQL、crawler_proxy（8020）和签名服务（8989），通过实际CLI验证健康、local身份、凭据列表、stdin上传、任务提交/取消、任务与结果查询以及204撤销响应。合成测试凭据已撤销，未改动原有凭据。

使用已有抖音凭据抓取短链 XRUcmA03DIA，任务 `227b7695-2e25-42ad-9959-de705d192630` 已 succeeded。CLI结果查询返回2条记录：视频基础信息与包含1个商品的商品采集记录。可复查：

```bash
./data/bin/crawler-cli crawler_proxy job get 227b7695-2e25-42ad-9959-de705d192630
./data/bin/crawler-cli crawler_proxy job results 227b7695-2e25-42ad-9959-de705d192630
```

曾因虚拟环境引用已清理的/tmp解释器导致执行环境不可用；本机现已将解释器恢复到data/python，并重建虚拟环境链接，保留原已安装依赖。运行数据与解释器均不纳入Git。
