# Cookie 同步422修复

用户反馈实际抖音同步422，细分固定校验错误后确认为后端逐段 name=value 检查拒绝请求。该检查错误地将浏览器完整 Cookie header 当作可按分号严格拆分的结构。

修复：header 作为 opaque 字符串保存，仅检查非空、64KiB上限和 CR/LF；不拆分或改写。回归测试使用空名称、裸片段、带分号值与末尾分号的合成 header，经过 handler/service/AES-GCM 后逐字一致。空白和换行仍422。校验错误仅返回固定描述，不回显 Cookie。

另补齐 Chrome/Edge 扩展上传的 OPTIONS 预检及实际响应 CORS；仅允许 extension Origin 上传，普通 Web Origin 与扩展管理访问仍403。它是独立发现的问题，不是此次已确认的422原因。

Go 测试和扩展行为测试通过。本机服务已重启，合成请求确认 Cookie 格式检查通过且在后续故意无效的 browser_id 处停止，无测试凭据写入用户数据库。实际用户同步结果需重试确认。
