# ui_crawler 独立前端范围

原嵌入式凭据同步页不是采集管理端，已从 Go 服务移除。独立前端由当前 new_ui 工具生成，使用 media_agent 的 ui_example 模板；认证使用 ui_workflow 相同的 /api/auth/me 入口，个人 Token 只从本机 .env 读取。

| 能力 | 当前范围 |
|---|---|
| 生成器 / 分层 | 当前仓库生成，独立 React/Vite 工程 |
| 认证 | 真实 media_agent HTTP 入口；已按用户授权申请独立api.access Token并私密配置到.env，真实身份与proxy归属验证通过 |
| 任务提交、取消、结果视图 | 已建立 UI 和真实请求客户端；后端 API 尚未实现 |
| 自动化任务 UI 验证 | 明确使用测试替身，不代表真实抓取 |
| 平台集成 | 待独立验收后实施 plugin 入口，当前不部署 |

当前不能宣称完整抓取管理端完成。真实执行仍需现有设计中的 jobs、results、worker 和原内核适配。新 UI 不提供 Token 输入框，也不以浏览器扩展作为 media_agent 认证前提。

验证结果：前端编译、分层检查、Biomе检查、7项单元测试及3项Playwright接口替身场景通过。真实浏览器已通过media_agent认证，credentials返回200，Owner一致，浏览器请求不含Bearer。当前任务API返回404，UI明确展示未接入。
