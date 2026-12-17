# Luban 5.2.0 单版本导表

自 [v0.9.0](releases/v0.9.0.md) 起只支持 `v5.2.0`。业务项目以锁定的 AIFD 标签为准。[更新策略](update-policy.md)允许实验 API 破坏式收敛。历史对照、真实安装与验收范围见[专项实测](luban-5-validation.md)。

## 安装和迁移

1. 在开发机或 CI 准备匹配架构的 .NET 10 运行时和 7-Zip。无需 .NET SDK。`AIFD_DOTNET` 可指定隔离的 `dotnet` 主机，`AIFD_7Z` 可指定 `7zz` 或 `7z`。工具不修改全局配置。
2. 在项目根执行下列命令。`tools install` 默认集合仍含 protoc、protoc-gen-go 和 Luban。只安装其他工具时不需要 Luban 的前置软件。
3. 把项目脚本换成下面的显式参数。扫描 `bigint`、绝对值超过 2⁵³−1 的 `long`、旧模板、按位置读取带索引列表的调用方。大编号评估无损字符串并同步引用，不能直接批量改成 `long`。重新生成并编译 Go 调用方，区分 `GetDataList()` 的位置和 `Get(...)` 的业务键。

```sh
aifd tools install --tool luban --dry-run
aifd tools install --tool luban
aifd tools doctor
```

[安装器](../aifd-tools/internal/installer/luban.go)同时准备生成器和 Agent CLI。`aifd.lock` 只保存 `tools.luban: v5.2.0`，初次无锁可安装。其他值或占位版本要求显式 `tools install --tool luban` 迁移。所有请求的工具都成功后才替换锁。无旧版选择、自动降级、`--luban`、`AIFD_LUBAN` 或 PATH 回退。

- [固定资源与目录摘要](../aifd-tools/internal/luban/release.go)覆盖 `Luban.7z`、`Luban.Agent.7z` 和可选 `Luban.Mcp.7z`。默认从 GitHub 发布页下载。离线时将官方原名文件放入 `AIFD_LUBAN_ARCHIVES` 指向的目录。自定义安装清单只能为同版同类型资源指定下载根，不改变摘要。
- 解压前检查 SHA-256、路径、冲突、链接和展开规模。保留各发布目录及依赖。发布包与解压后的内容分别校验。再次安装会重新核对文件并探测 Agent，可离线复用。核心工具安装还要通过最小样表真实生成。
- 主程序与 Agent 的 `--version` 均不适合判断可用性。`tools doctor` 显示锁、实际路径、.NET 运行时及 Agent 能力。该命令还检查其余必备工具，缺少可选 MCP 不影响成功。
- `.aifd/tools.lock` 是操作系统管理的项目互斥文件，进程退出自动解锁。安装与导表并发冲突时明确失败。强制重装先准备新目录，再暂存旧目录并整体改名。切换失败恢复旧目录，中断后目标缺失时下次安装先恢复。若正式目录和 `.previous` 同时存在，先核对两者再处理遗留备份。

## 开发者、Agent 和 CI 使用同一组参数

以[上游 table-variants 样例](https://github.com/focus-creative-games/luban/tree/v5.2.0/tests/fixtures/table-variants)为例。以下 POSIX shell 在样例项目根调用，使用同一组条件确认英文物品表并生成候选。`all` 是 `luban.conf` 里的目标，`go-bin` 才是生成格式。

```sh
set -- --conf luban.conf --target all --variant default=en \
       --expect-table TbItem=en --expect-table TbGlobal=en

aifd config schema "$@" --json
aifd config check "$@" --json
aifd config gen "$@" --format go-bin --out build/candidate-en --json
```

| [入口](../aifd-tools/cmd/aifd/config.go) | 执行和结果 |
|---|---|
| `schema` | 查询 Agent 编译后的完整 schema v2。可先不指定预期，传了就核对 |
| `check` | 同条件执行 schema、选表断言和 validate，返回实际表和输入摘要，不写生成物 |
| `gen` | 每次重新执行完整检查，然后严格生成。要求新的输出目录。候选含 `cfg/`、`data/` 和 `manifest.json` |

### 参数和边界

- 未传 `--project` 时向上找 `aifd.lock`。`--conf`、`--out` 和命令行资源路径相对项目根，配置内的定义和数据目录相对配置文件。只在可信项目中运行，使用标准 JSON 配置，`xargs` 留空。支持 `--timeout`，默认总时限 5 分钟。
- 支持重复 `-x`，只接受 `pathValidator.rootDir`、`l10n.provider=default`、`l10n.textFile.path` 和 `l10n.textFile.keyFieldName`。例如 `-x pathValidator.rootDir=game -x l10n.provider=default -x "l10n.textFile.path=*@tables/Datas/l10n/texts.json" -x l10n.textFile.keyFieldName=key`。三个阶段共享这些参数。项目根需包含资源和表数据。
- 每个 `--variant` 传一个键值。`--variant TbItem=zh` 自动要求该表实际为 zh。`default=en` 用于校验和生成时至少提供一条 `--expect-table`，项目须逐项声明所有必须切换的表。局部选择优先。按编译后全名匹配，缺表、重复、未命中或预期冲突均失败。未声明的共享表展示实际选择，允许无变体。
- 字段的 `variants` 不能证明实际取值。仅依靠字段变体、局部导出、自定义模板或其他语言时，直接用同版上游工具并自行验收。AIFD 已移除 `.aifd/config.args`、`--extra` 和任意参数透传。`proto gen` 的参数文件不变。未实现的 `config diff`、`config hotreload` 返回用法错误。

### 失败与发布

`--json` 的 stdout 只输出一个对象。检查 `version`、`command`、`ok`、`exitCode`、`stage`、`errors` 和 `result`。上游失败另带 `upstreamExitCode`。0 为成功，1 为数据校验失败，2 为配置或选表失败，3 为用法错误，4 为工具、输入快照、协议或发布故障。Agent 的报告在 stdout，主生成器的报告在 stderr。进程与报告必须一致。日志仅提取有限错误上下文，外发前仍需业务侧脱敏。

[生成流程](../aifd-tools/internal/luban/workflow.go)在任务前后核对配置、数据、定义和指定资源的内容摘要。输出不能覆盖已有路径、落入输入目录或通过链接越界。严格生成使用 `-c go-bin -d bin`，Go 包固定使用 [AIFD 读取器](../aifd-config/adapters/luban/bin/bytebuf.go)。只在独立临时目录生成，按 `outputDataFile` 核对实际文件集合。清单记录 CLI 构建身份、发行包摘要、目标、参数、实际表定义和文件 SHA-256。最后同卷改名交付。临时目录不是发布输入。

**业务验收**由使用生成包的项目负责。在隔离构建中编译全部调用方，使用 `NewTables` 加载每份数据并断言 `Remaining() == 0`，另验外键、行值、缺失键、联合索引和各个独立索引。服务只加载已验收的数据和程序。类型或查询签名改变时一起重建发布。兼容的数据更新才走 [Reload](../aifd-config/README.md)，串行检查 `err`、`Applied` 和 `Issues`。回滚恢复之前验收过的程序和数据。

## AI 接入

开发时先查询实际定义、类型和输入文件，修改源表，校验并审查共享表差异。例子中英文版应为 `ItemEn` 和 `item_en.json`，中文版为 `Item` 和 `item_zh.json`。增加英文描述后，三套生成包中的 `ItemEn.go` 都可能变化，二进制仅英文 `tbitem.bytes` 应变化。

按任务引用[固定提交的官方 Skills](https://github.com/focus-creative-games/luban/tree/fc1d7ce7792393d9928869f610eb3584590c5ac9/ai/skills)。表设计和加表用 `luban-schema-design`、`luban-add-table`，填表和校验用 `luban-excel-fill`、`luban-validator`，排错和读取用 `luban-generate-debug`、`luban-runtime-load`。业务规则与来源仍以项目为准。

需要 IDE 集成时执行 `aifd tools install --tool luban-mcp`。通过 `tools doctor` 取得组件路径，使用同一个 dotnet 主机运行 `Luban.Mcp.dll`，子进程 PATH 优先使用该主机目录，`LUBAN_AGENT_DLL` 和 `LUBAN_DLL` 指向项目同版 DLL。不会自动注册 IDE 或常驻服务。MCP 查询工具没有变体参数，且允许覆盖路径和直接生成。变体任务和 CI 均使用 AIFD CLI。仅在能够约束路径、参数和工具权限的可信 IDE 中选用 MCP，检查嵌套返回内容的 `ok` 和 `exitCode`。
