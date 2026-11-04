# 本地试用补齐

> 此文记录前一阶段实现；当前 local 已取消配对，最新行为以 [local-simplification.md](local-simplification.md) 为准。

根页、JS/CSS 静态资源已嵌入 Go 二进制，自定义路由位于 crawler_proxy/router.go；API 路由仍来自 IDL。页面展示安装指引、一次配对码、元数据与撤销按钮，响应式窄屏可用。

CookieBridge 子模块在 proxy 分支修改。默认 worker 为 proxy-background.js，复用原平台 Cookie 提取，禁用旧公共桥的连接/事件路径；不回退到任意客户端账号。新增本机 host permissions 与配对 popup；设备令牌只在后台使用，popup 消息不包含令牌/Cookie，storage 不保存 Cookie 原文。

验证：根 make check、generation-check 通过；Node 直接运行 extension/tests/proxy.test.cjs 的三个行为测试通过；隔离浏览器验证页面空态/生成码、模拟 Chrome Cookie API 的实际 worker 与临时真实服务完成配对上传、页面显示与设备撤销。另验证 popup 配对交互、桌面及390px窄屏布局，无脚本错误或水平溢出。

测试使用合成 Cookie 和独立临时 PostgreSQL，未读取用户浏览器数据；尚未在用户的真实 Chrome/Edge 配置里安装扩展。测试实例及测试数据库已关闭，用户的 8020 服务继续运行新版管理页。
