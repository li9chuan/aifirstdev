# 未发布变更

当前发布说明见 [v0.9.0](v0.9.0.md)。业务项目以锁定的根模块版本为准。

## 可选 HTTP-01 域名验证

[原生 HTTPS 入口](../../aifd-proxy/adapters/httpserver/README.md#acme-部署条件)增加 `acme_challenge = "http-01"`。公网 80 只在验证时用于响应当前域名和令牌，业务 HTTPS 可使用独立端口。已有配置仍使用 TLS-ALPN-01 和公网 443。两种方式共用原有账户恢复、证书缓存、续期调度和热更新逻辑，测试与正式环境隔离。

[运行示例](../../aifd-examples/native-https/README.md)提供 `-acme-challenge` 和 `-http-challenge-addr`。接入者需确保公网验证端口能到达选定的监听地址，并将私有缓存放在发布目录之外。
