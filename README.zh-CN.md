# aiFirstDev

[English](./README.md) | 简体中文

**v0.8.0 提供独立凭据验证、可选账号中心与可撤销会话、Proxy 到期与重检策略。账号 API 与存储格式不兼容旧版，升级前阅读 [迁移说明](docs/releases/v0.8.0.md)。**

[v0.9.1](docs/releases/v0.9.1.md) 支持通过 HTTP-01 自动签发和续期证书，业务 HTTPS 可使用独立端口。默认验证方式仍为 TLS-ALPN-01。

[v0.9.0](docs/releases/v0.9.0.md) 要求 Go 1.27.5 及以上，仅支持 Luban 5.2.0。重新生成配置表前请阅读[迁移说明](docs/luban-5-design.md)。

[v0.8.3](docs/releases/v0.8.3.md) 修复 Proxy Web 和 desktool 示例依赖的 Vite 开发服务器漏洞。

按新邮件入箱续期的个人邮箱 TTL 见 [v0.8.2](docs/releases/v0.8.2.md)，只读身份解析与离线导入清理见 [v0.8.1](docs/releases/v0.8.1.md)。

此前补丁 [v0.7.1](docs/releases/v0.7.1.md) 修复 WebSocket 升级与关闭交错时的连接遗漏，公共 API 与协议保持不变。

升级前阅读 [v0.7.0 发布说明](docs/releases/v0.7.0.md)，迁移日志导入、handler、Stat 调用和数据消费；HTTPS/WSS 接入与边界见 [v0.6.0](docs/releases/v0.6.0.md)，更早版本的邮件迁移要求见 [v0.5.0](docs/releases/v0.5.0.md)。
文档随所在源码快照维护，业务项目使用所锁定版本的文档和规则。

本版本要求 Go 1.27.5 或更新版本；前端开发使用 Node.js 24.22.1 LTS 或更新的 24.x 版本。
正式仓库为 [li9chuan/aifirstdev](https://github.com/li9chuan/aifirstdev)。
桌面示例当前面向 Windows amd64，使用 Wails 3 beta.34。

aiFirstDev 是面向 AI 优先开发的轻量后端框架，框架包共享一个根 Go module 和整套版本，
两个示例以独立 Go module 加入本地 workspace。当前 runtime 先覆盖游戏后端，但框架组织语言使用 user/service
runtime，业务应用按领域命名自己的后端服务，便于扩展到 Wails 工具、桌面应用和其他业务后端。

框架目录保持明确的职责、接口和依赖边界，业务项目按正常方式编写 feature 代码；
这些职责模块统一发布，不分别维护 Go module 版本：

- [aifd-contracts](aifd-contracts/README.md)：最小公共契约。
- [aifd-auth](aifd-auth/README.md)：账号中心和 proxy 共享的签名 ticket。
- [aifd-account](aifd-account/README.md)：登录身份、全局 account_id、provider 绑定和登录 payload/token 签发；业务 uid、owner、realm 映射由业务项目维护。
- [aifd-client](aifd-client/README.md)：Go 客户端连接、登录、消息路由和请求。
- [aifd-config](aifd-config/README.md)：typed 配置 bundle 生命周期、校验、manifest diff 和 Luban bundle builder 适配。
- [aifd-llm](aifd-llm/README.md)：provider-neutral 的 LLM 请求、响应、stream、错误和 adapter 契约。
- [aifd-log](aifd-log/README.md)：本地文本日志、typed CSV Stat，以及大小与自然日切分。
- [aifd-observe](aifd-observe/README.md)：可观测事件、可选日志适配、异步 sink 和有界查询。
- [aifd-proxy](aifd-proxy/README.md)：客户端网关契约、session、投递和适配。
- [aifd-robot](aifd-robot/README.md)：集成测试机器人、运行组、行为和统计。
- [aifd-rpc](aifd-rpc/README.md)：RPC 契约、路由、分发器和适配。
- [aifd-rdb](aifd-rdb/README.md)：持久化 saver 原语和存储适配。
- [aifd-runtime](aifd-runtime/README.md)：user/service runtime、user store、module lifecycle 和配置/lifecycle 辅助。
- [aifd-schema](aifd-schema/README.md)：proto/message 描述、兼容性检查和 RPC 绑定。
- [aifd-tools](aifd-tools/README.md)：CLI、工具安装和预留的更新命令。
- [aifd-rules](aifd-rules/README.md)：AI 规则、skills、模板和 checklist。
- [aifd-plugins/mail](aifd-plugins/mail/README.md)：可选邮件存储、邮箱访问和 runtime 模块，由应用入口显式组合。
- [aifd-examples](aifd-examples/README.md)：业务形态示例；`minigame` 展示完整游戏后端框架链路，`desktool` 展示桌面工具。

依赖方向必须保持单向：

```text
business projects
  -> aifd-runtime
       -> auth/account/client/config/observe/proxy/robot/rpc/rdb/schema
       -> aifd-log
  -> aifd-llm

infrastructure -> aifd-contracts / aifd-log (as needed)
aifd-log -> standard library + Lumberjack
```

`aifd-config`、`aifd-llm`、`aifd-log`、`aifd-observe`、`aifd-proxy`、`aifd-robot`、
`aifd-rpc`、`aifd-rdb` 和 `aifd-schema` 不理解 player、world、feature、DBPlayer、
具体 `.proto` 文件、真实 Luban 表或业务 prompt 策略。`aifd-runtime` 负责提供
`service.Service` 和 `user.Runtime`；游戏、玩家、世界等词汇只属于业务示例，不是框架公共 API。

当前仍处于新框架设计阶段。框架 API 优先破坏式收敛到最小业务门面，不为旧实验接口保留
兼容 wrapper；复杂度应沉到框架层，业务项目只接触必要的业务参数和领域对象。

模块分类和未来 `aifd-core` 准入规则见 [docs/module-boundary.md](docs/module-boundary.md)。
Scope runtime 的组织原则见 [docs/scope-runtime.md](docs/scope-runtime.md)。

## 文档导航

- [按任务查找文档与代码](docs/README.md)：使用说明、设计依据、实现和测试入口。创建业务项目先读[业务接入](docs/application-integration.md)。
- AI 开发与审查：从[Agent 规则](AGENTS.md)进入；[rules 使用入口](aifd-rules/README.md)说明资料分工，[skills 索引](aifd-rules/skills/README.md)按任务选择流程。
- 代码审查：[项目与 Feature 代码评审](aifd-rules/skills/runtime-feature-review/SKILL.md)按范围引用已有[评审清单](aifd-rules/checklists/review.md)。
- 设计依据：[模块边界](docs/module-boundary.md)、[runtime 组织原则](docs/scope-runtime.md)、[更新策略](docs/update-policy.md)。上方模块链接进入各自用法和相关工作流，接线参考[示例入口](aifd-examples/README.md)。
- 公网安全接入：[原生 HTTPS/WSS](aifd-proxy/adapters/httpserver/README.md)支持可选手动证书、免费 ACME 自动申请及续期，不依赖反向代理；[最小示例](aifd-examples/native-https/README.md)在根模块直接运行。

## 快速开始

AI 优先指开发工作流：通过仓库规则、skills、模板和可复现检查，帮助 AI 在模块边界内开发。
应用运行时不要求接入 LLM；`aifd-llm` 是可选模块。

安装 Go 1.27.5 或更新版本和 Git，启动内存存储后端示例：

```powershell
git clone https://github.com/li9chuan/aifirstdev.git
cd aifirstdev/aifd-examples/minigame
go run ./cmd/minigame
```

另开终端，进入同一个 `aifd-examples/minigame` 目录：

```powershell
go run ./cmd/client -uid 1001 -counter-delta 1
```

在刚启动的服务上，客户端会输出 `auth ret=0` 和计数器 `value=1`。
默认使用本地 RPC 和内存存储，无需启动 Redis 或 NATS。按 Ctrl+C 停止服务。
分离服务模式见 [minigame](aifd-examples/minigame/README.md)，桌面示例见
[desktool](aifd-examples/desktool/README.md)。桌面构建还需要 Node.js/npm 和固定版本的
Wails CLI；Windows 安装包构建需要 NSIS。

## 在其他 Go 项目中使用

在本仓库以外已经初始化的 Go module 中，锁定整套框架，源码按需 import 当前版本的包。
使用统一框架版本：

```powershell
go get github.com/li9chuan/aifirstdev@v0.9.1
go install github.com/li9chuan/aifirstdev/aifd-tools/cmd/aifd@v0.9.1
```

框架、CLI 和官方插件共用根 `go.mod/go.sum`，一次发版只使用一个根标签。
两个示例保留独立 `go.mod` 用于消费验证和构建隔离，不单独发 tag。
详见[版本与更新策略](docs/update-policy.md)。

`aifd update` 目前是预留占位入口，只打印提示，不检查、下载或执行更新。
第三方工具版本继续由 `aifd.lock` 固定。

## 构建与验证

需要 Go 1.27.5 或更新版本、Node.js 24.22.1 或更新的 24.x 版本及 npm，以及 PowerShell 5.1 或 7。
将 `go`、`node`、`npm` 加入 PATH，在仓库根目录执行：

```powershell
.\scripts\verify.ps1
```

如果 Windows PowerShell 5.1 阻止本地脚本执行，可使用
`powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\verify.ps1`，仅对本次进程生效。

脚本使用 `npm ci` 安装锁定的前端依赖，测试并构建 desktool 前端和 proxy Web 客户端，
再读取 `go.work` 中的根 module 和两个示例，关闭 workspace 后分别执行
`go test -mod=readonly -count=1 -timeout=2m ./...`，避免 workspace 的依赖版本覆盖各自声明。
根目录直接执行 `go test ./...` 覆盖框架包，不包含两个嵌套示例。首次执行需要联网下载依赖。

desktool 的 Go 入口 embed `frontend/dist`，因此必须先构建前端，再运行该模块的 Go 测试。
前端构建产物和安装器下载文件只在本地生成，不纳入版本控制；protobuf 源码、生成绑定和依赖锁文件保留在仓库中。

未设置 `AIFD_NATS_URL` 时，两个外部 NATS 集成测试会跳过。设置为可连接的测试 NATS 服务地址后才会运行，
验证脚本不会启动外部服务。原生桌面运行和 Windows 安装包构建是独立检查，见 [desktool](aifd-examples/desktool/README.md)。
原生 ACME/Pebble 集成测试还需 `integration` tag 和 `AIFD_PEBBLE_BIN`，默认脚本不执行，见 [HTTPS 验证](aifd-proxy/adapters/httpserver/README.md#验证)。
邮件的真实 Redis 测试使用 `AIFD_REDIS_SERVER` 或 PATH 中的可执行文件；缺失时默认跳过，
`AIFD_MAIL_REDIS_REQUIRED=1` 可要求缺失即失败，见 [Mail 验证](aifd-plugins/mail/README.md#验证)。

## 许可证

Copyright 2026 aiFirstDev contributors。项目使用 [Apache-2.0](LICENSE) 许可证。
第三方组件保留各自许可证；桌面打包素材和模板的归属见
[第三方声明](aifd-examples/desktool/THIRD_PARTY_NOTICES)。
