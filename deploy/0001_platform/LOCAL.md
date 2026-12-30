# 本机 Docker 网桥接入 Media Crawler

用于 Linux 宿主机和同机的 Infra 容器。网桥用明文 HTTP，仅在可信、隔离的开发网络使用。以下命令从仓库根目录执行。

## 选择网桥和启动入口

1. 按[只读部署说明](../README.md#infra)准备专库、迁移、签发者和 JWKS。确认 Go 服务以 `conf/infra.yaml` 监听 `127.0.0.1:8023`，日志含 `mode=infra`、`manage=false`、`execution=false`。不要把服务绑定到所有网卡。
2. 用 `docker network inspect <网络名>` 查看控制面和 Agent Gateway 共用的网络。核对 `IPAM.Config` 的 IPv4 子网及网关。以下示例假定子网为 `172.20.0.0/16`，网关为 `172.20.0.1`，按实测替换。脚本校验私网地址和前缀，无法确认网桥归属。
3. 在不含发布令牌的终端启动前台转发。进程退出即关闭入口。只监听网关的 8023 端口，目标固定为回环上的 Go 服务。

```bash
python3 -IB deploy/0001_platform/local.py serve --gateway 172.20.0.1/16
```

| 请求 | 用途 |
|---|---|
| `POST /mcp` | Agent 查询采集能力 |
| `GET /v1/me` | 面板读取当前浏览者身份和操作权限 |
| `POST /v1/catalog` | 面板查询能力、本人任务和结果，扩展另凭已签名的作用域查询站点摘要和回执 |

来源 IP 必须属于指定子网，Host 必须等于网关地址和端口。拒绝带 Origin、查询串、路径别名、分块或压缩请求，不转发 OAuth、旧凭据接口或健康检查。仅转发 Authorization、Content-Type、Accept 和 Mcp-Protocol-Version。请求和响应各限 1 MiB。Go 服务仍逐次核验签名、来源、操作和资源归属。

## ServiceSpec v2 预览和发布

使用上面核对过的网桥来源。按[工作区接入](README.md)构建插件并将 Infra CLI 加入 PATH。示例只打包 MCP 和只读面板，已有扩展查询时保留 `--bridge`。发布环境通过密钥管理注入 `SERVICE_CREDENTIAL`。

```bash
export CRAWLER_ORIGIN=http://172.20.0.1:8023
export PLATFORM_URL=http://127.0.0.1:18000
export RELEASE_DIR="$PWD/crawler-local-release"
python3 -IB deploy/0001_platform/prepare.py --service-origin "$CRAWLER_ORIGIN" \
  --version 1.0.0 --release-dir "$RELEASE_DIR"
(cd "$RELEASE_DIR" && sha256sum -c SHA256SUMS && infra service preview -f service.yaml)
```

网桥只转发已签发的服务身份及请求原始字节，扩展的持钥证明止于 Infra。v2 在管理后台分别核准 MCP 和管理 API 的实际网络目标，不要求修改代理环境变量。首次从 v1 迁入时保留原地址，待平台确认切换和实际调用通过后再处理旧配置。

## 旧环境预览和发布（仅 v1）

`local.py serve` 可供两个版本共用。`local.py preview` 和 `local.py publish` 仅适用于未迁入的旧服务。

按[旧版接入说明](V1.md)构建插件。将 `infra` 放入 PATH 或用 `INFRA_CLI` 指定可执行文件。预览通过同目录的 [register.py](register.py) 调用 CLI 离线校验。它不读取平台状态，不向子进程传递发布令牌。归档目录必须尚不存在。

```bash
python3 -IB deploy/0001_platform/local.py preview --gateway 172.20.0.1/16 \
  --plugin --version 1.0.0 --release-dir /tmp/media-crawler-review
(cd /tmp/media-crawler-review && sha256sum --check SHA256SUMS)
```

确认归档里的 `service.yaml` 指向 `http://172.20.0.1:8023/mcp` 和 `http://172.20.0.1:8023/v1`，核对面板版本及脚本摘要。发布会再次读取当前模板和构建产物，审核后须保持相同文件、版本和网关。

在 Infra 侧保留现有服务、签发者和授权，向 `CONTROL_MCP_PROXY_PRIVATE_ORIGINS` 和 `MCP_PROXY_PRIVATE_ORIGINS` 追加精确来源 `http://172.20.0.1:8023`。为 `crawler-provider` 单独核准该来源和 `media-crawler`。将服务加入 `INTERNAL_SERVICE_IDS`，把[只读策略](policy-panel.json)里的服务项替换为实际地址后合并到 `SERVICE_POLICY_FILE`，初始保持停用。

**以下命令会写入固定平台 `http://127.0.0.1:18000`。** 仅在审批后，由受控环境注入 `REGISTRATION_TOKEN` 和安装插件所需的 `PLUGIN_ADMIN_TOKEN`。命令行不接受令牌和平台地址。

```bash
python3 -IB deploy/0001_platform/local.py publish --gateway 172.20.0.1/16 \
  --plugin --version 1.0.0
```

- 先看 CLI 退出码和回执。若插件已安装但目录失败，回读版本和摘要匹配后，在同一命令追加 `--spec-only`，仅使用注册令牌补交。
- 核对目录、面板归属及内部发现的 `oauth_required=false`，再启用运行策略并绑定一个测试工作区。验证工具列表、本人任务和原有 Workflow。
- 省略 `--plugin --version 1.0.0` 会用仅工具声明完整覆盖目录，移除面板关联。回退前先停用策略并解除绑定，保留内部服务预留项。
- 网桥返回 403 时检查来源、Host 和 Origin。若响应来自后端，按其错误码检查凭据和权限。502 时检查回环服务是否可用、响应是否超限、截断或重定向。

运行 `python3 -IB deploy/0001_platform/test_local.py` 可用临时回环端口和模拟发布脚本验证转发与命令行行为。

## 恢复现有只读进程

本机 18000 实例使用用户级 systemd 临时单元。进程异常退出会重试，主机重启后需重新启动。仅当已有安装目录、平台数据库、签发者和 JWKS 可用，且网关仍为 `172.20.0.1/16` 时使用下面的命令。先用 `systemctl --user is-active media-local-crawler media-local-crawler-mcp` 检查状态，只启动未运行的单元。安装目录和 `read-only.env` 留在本机，勿上传。

```bash
dir="$HOME/.local/share/media-infra/media/crawler"
systemd-run --user --collect --unit=media-local-crawler --working-directory="$dir" \
  --property=UMask=0077 --property=Restart=on-failure --property=RestartSec=5 \
  --property=EnvironmentFile="$dir/read-only.env" "$dir/crawler" -config "$dir/infra.yaml"
curl -fsS http://127.0.0.1:8023/health
systemd-run --user --collect --unit=media-local-crawler-mcp --working-directory="$dir" \
  --property=UMask=0077 --property=Restart=on-failure --property=RestartSec=5 \
  /usr/bin/python3 -IB "$dir/local.py" serve --gateway 172.20.0.1/16
```

地址未变且版本一致时无需重复发布。网桥变更时，v2 按新地址预览、确认影响、批准两个网络用途并重新绑定。旧环境另核对文件中的发布来源、运行策略和两处代理许可。恢复后复验面板和能力查询。
