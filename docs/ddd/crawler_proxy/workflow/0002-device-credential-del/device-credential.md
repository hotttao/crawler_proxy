# 已废弃：local 设备配对流程

用户明确 local 为单人使用，取消配对码、设备令牌与设备授权。原流程由 credential service 的单聚合同步/查询/撤销用例替代，无跨聚合协调，不再创建 workflow。media_agent 集成身份待实际接入设计，不提前复用此流程。
