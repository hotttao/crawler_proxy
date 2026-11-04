# 独立前端落地

- [x] 使用现有new_ui生成ui_crawler，补充template路径选项。
- [x] 独立Shell、任务/结果页面、i18n与类型化API客户端。
- [x] .env服务端代理复用media_agent身份校验，页面无Token输入框。
- [x] 移除Go内嵌管理页，独立前端作为管理入口。
- [x] 编译、分层检查及隔离浏览器认证/任务界面场景验证。
- [x] 按用户指示申请个人api.access Token并写入.env，真实media_agent与crawler_proxy识别相同Owner。
- [ ] 用户验收独立UI；真实任务执行依赖后端任务API。
- [ ] 独立验收通过后再作为plugin接入agent_platform。
