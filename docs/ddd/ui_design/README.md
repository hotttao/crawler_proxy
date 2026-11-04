# 采集管理 UI

管理端为独立的 ui_crawler（new_ui 生成），按 ui_workflow 的 L0/L1/L2/L3 分层运行。先验收独立模式，再接 agent_platform plugin。旧 Go 内嵌凭据页退役。

- [任务与结果交互](crawler-flow.md)
- [独立模式与身份归属](state-ownership.md)
- [历史凭据同步说明](credential-flow.md)
