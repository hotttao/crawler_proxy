# 契约源

配置源为 config/config.proto；服务 HTTP 契约为 <service>/*.proto，包含 Hertz 与 OpenAPI 双注解。生成类型在 internal/hertz_gen/，禁止手工修改。

第三方 api.proto（CloudWeGo Hertz）与 google/api/{annotations,http}.proto（Google APIs）从原 media_agent 的同名路径迁入，保留原内容及许可证注释；它们仅为生成器依赖。
