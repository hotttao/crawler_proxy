# 状态与认证

独立模式仅绑定127.0.0.1。media_agent个人API Token由用户放入ui_crawler/.env；Vite服务端在固定白名单代理路由上注入Authorization，浏览器只发同源请求，不读取、存储或回显Token。密钥变量不使用VITE_前缀，不进入define或前端构建。修改.env后重启。

/api/auth/me复用media_agent身份验证；/crawler-api代理到crawler_proxy，其身份边界再次使用请求携带的Token取得业务User.id，数据归属不由页面指定。环境Token属于本地单人独立运行，不能作为以后多人plugin的共享用户凭证。plugin阶段使用宿主的真实用户会话，不使用固定.env Token替代所有用户。

前端仅缓存User视图在内存；任务和结果状态由服务端拥有，URL存导航筛选，页面内存存表单与加载错误。不依赖CookieBridge完成media_agent认证。媒体平台登录Cookie是不同的凭据，抓取需要时仍须合法提供，浏览器扩展仅是可选采集入口。
