# 变更记录

## 2026-11-02：服务技术边界调整
依据用户澄清，Web/业务服务改为 Go Hertz，遵循 media_agent harness；Python 仅负责薄采集适配。任务与授权语义保持一致，增加明确的进程输入/结果协议。首版本地数据库统一 PostgreSQL，不再提前提供 SQLite 适配。
