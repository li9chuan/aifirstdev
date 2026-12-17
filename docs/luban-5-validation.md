# Luban 5.2.0 验收与复验

[接入与设计](luban-5-design.md)。以下记录分别说明发布前的专项验收结果、升级前 v0.8.3 的问题及上游原生行为。2026 年 12 月 17 日，Windows x64，Go 1.27.4，隔离的 .NET 10.0.16。

## Luban 专项验收

| 验收项 | 结果 |
|---|---|
| 真包安装 | 从官方发布地址冷安装，`tools doctor` 退出 0。离线目录的三份真包也能安装。两个核心组件与可选 MCP 共用一个 `tools.luban: v5.2.0` 锁。中文、空格路径可用 |
| 安装异常 | 错摘要不切换，离线复用成功。删去 Agent DLL 后拒绝复用，强制重装恢复。项目互斥、旧锁显式迁移及保留其他工具项通过。目录切换中断和改名失败采用独立单元测试模拟 |
| AIFD CLI 复跑 41 组样例 | 27 组生成并逐文件匹配上游。8 组数据失败、2 组无默认表的结构错误、1 组静默回退被拒绝。字段变体的 3 组显式全局选择缺少表级断言，按当前命令边界返回用法错误。所有失败均无目标目录 |
| 较大工程 | 修正后的样例经 AIFD 生成 205 个 Go 文件及 52 份数据，所有文件与直接调用上游时的散列相同 |
| 真实消费与隔离 | 合计 28 个成功包、92 份数据。独立 Go 模块依赖已发布的 v0.8.3 读取器，禁用 workspace 和本地替换，全部编译读回且剩余字节为零。拒绝覆盖既有目录。构造断引用时诊断包含文件与字段 |
| MCP | 从新安装目录以 stdio 启动，完成初始化、列工具、查表、校验、断引用及生成。未注册到用户 IDE |
| 工程验证 | `scripts/verify.ps1` 的两套前端测试及构建、三个 Go 模块测试均通过。未设置 `AIFD_NATS_URL`，两项外部集成跳过。另通过工具包 vet 和 Linux amd64、macOS arm64 CLI 交叉编译 |

### 如何复验 AIFD

在仓库根用 PowerShell 执行。真包测试显式启用，缺省从官方地址下载。离线复验时，事先将 `AIFD_LUBAN_ARCHIVES` 设置为三份原名 7z 包所在目录。`AIFD_DOTNET`、`AIFD_7Z` 可覆盖本机路径。测试只写临时项目。

```powershell
$env:AIFD_TEST_LUBAN = '1'
go test -mod=readonly -count=1 -timeout 150s ./aifd-tools/... ./aifd-config/...
```

[真包回归测试](../aifd-tools/cmd/aifd/luban_integration_test.go)覆盖安装、迁移、真实校验、生成和失败隔离。[工作流单测](../aifd-tools/internal/luban/workflow_test.go)覆盖协议、变体、越界路径、源变化和输出集合。下文扩展矩阵是本次单独执行的验收。复跑时将样例放在项目根内，按各组指定的 `--conf`、`--target`、`--variant` 和 `-x` 执行 `config gen --format go-bin --out <独立新目录> --json`。对表级变体增加 `--expect-table TbItem=<值>`，比较退出码、结果、清单与文件散列。原生工具回退成功的 typo 组在 AIFD 应返回 2。

## 升级前的审查发现

以下按影响排序。行号均指 AIFD v0.8.3 快照，以下问题用于说明迁移原因。

| 严重度 | 位置与触发条件 | 证据与处理 |
|---|---|---|
| 高 | [配置命令](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/cmd/aifd/main.go#L265) 265–267、274–319 行。把 `config check` 加进 CI 或在正式目录直接生成 | 现有 check 打印 `planned` 并返回 0。真包严格校验失败仍会写文件，错误引用也能加载。改为实际校验、独立临时目录、进程与报告双重核对，失败禁止发布 |
| 高 | [生成参数传递](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/cmd/aifd/main.go#L295) 295–318 行。变体名或表名拼错 | 上游可成功生成默认数据。按表全名和预期变体核对实际 schema，拒绝不存在的表。不能仅依据退出码和文件数 |
| 高 | [默认清单](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/internal/installer/manifest.go#L113) 113–129 行、[解压与组装](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/internal/installer/installer.go#L352) 352–360、464 行起。只改版本锁再安装 | 仍查 ZIP 且只支持 ZIP、tar.gz。5.2 分成三个 7z 资源。按全名和固定摘要获取，保留各包完整目录，使用 .NET 10 真包探测 |
| 中 | [安装器](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/internal/installer/installer.go#L148) 148–151、639–648 行及[工具诊断](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/internal/toolchain/toolchain.go#L163) 163–178、199–218 行。复用、重装或探测异常 | 已存在就跳过，强制重装先删除。版本探测接受非零退出的非空文本，版本按子串匹配。应检查完整目录、固定摘要、能力与实际生成，再切换并可恢复 |
| 中 | [命令示例](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/README.md#L56) 56、62–63、94 行及[旧测试](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/cmd/aifd/main_test.go#L159) 159–185 行。照抄旧命令或只跑单测 | 5.2 拒绝透传的 `--out`。当前测试检查模拟入参，[安装测试](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/internal/installer/installer_test.go#L110)使用模拟 ZIP。同步改用项目目标、明确格式、独立输出根目录，补充真包和独立消费验证 |

**维护范围为 v5.2.0。** 主要风险集中在安装和生成流程。实测能复用现有 Go 读取器。保留旧版无法防止错表、断引用和失败覆盖。仓库跟踪文件中未找到 `luban.conf`、`.xlsx`、`.bytes` 或 `cfgtable` 业务生成目录，无法据此推断外部项目都能直接编译。

## 版本与样本

从[旧版发布资源](https://github.com/focus-creative-games/luban/releases/expanded_assets/v4.8.0)与[新版发布资源](https://github.com/focus-creative-games/luban/releases/expanded_assets/v5.2.0)取得下列文件，逐个与 GitHub 发布记录的 SHA-256 比对一致。旧版只作对照，安装清单只取 5.2.0 的三项。Microsoft.NETCore.App 10.0.16 使用[官方元数据](https://builds.dotnet.microsoft.com/dotnet/release-metadata/10.0/releases.json)的 SHA-512 验证。

| 版本 | 文件 | SHA-256 |
|---|---|---|
| 4.8.0 | Luban.zip | `4a75fc7d61a6443ceaf979dda7163af216ca4573e966a32a6005cfbaf7422829` |
| 5.2.0 | Luban.7z | `7c03de9736c52bc5603b6e6abedb06c5bfae839bdcbac6710867a343e0096b95` |
| 5.2.0 | Luban.Agent.7z | `238d6a44598a0789ec9b89b6e0fdf5190cdaac8f5a1cf6359e34f1028a76a8e5` |
| 5.2.0 | Luban.Mcp.7z | `2d6aa02f39fd2c17aefb97254f6fa69664485cd03d72d6f4abea7d268943def5` |

- 生成器报告的版本分别为 `4.8.0+d3afb2f` 和 `5.2.0+34289b1`（构建标识截短）。4.8 的运行配置要求 .NET 8，新版三个包均要求 .NET 10。7-Zip 可正常解压，测试机自带 bsdtar 3.5.2 无法读取 LZMA。
- [v5.2.0 样例源](https://github.com/focus-creative-games/luban/tree/fc1d7ce7792393d9928869f610eb3584590c5ac9/tests/fixtures)来自标签对应提交 `fc1d7ce7792393d9928869f610eb3584590c5ac9`。103 份文件逐一核对 Git blob SHA-1。发布包自报构建标识 `34289b1`，以资源 SHA-256 标识实测二进制，分别记录两种来源。
- [luban_examples](https://github.com/focus-creative-games/luban_examples) 使用本地副本，无法确认上游提交。MiniTemplate 的 `#demo.item.xlsx` SHA-256 前 14 位为 `73e691b6eb35f7`。DataTables 共 132 份文件，复制前后的目录摘要一致，见下文。
- Go 1.27.4，独立模块仅锁 `github.com/li9chuan/aifirstdev v0.8.3`，`GOWORK=off`、无本地 replace。通过[现有适配器](../aifd-config/adapters/luban/bin/bytebuf.go)的 `WrapByteBuf` 读表。源码和测试生成物在隔离目录中，原工程和系统运行时未修改。

## 上游原生工具的 41 组样例

对每一组分别直接执行 Agent `validate` 和主生成器 `--strict --errorFormat json`。即使校验失败也在新的隔离目录继续试生成，专门观察失败副作用。复核两个进程退出码、JSON 的 `ok` 和 `exitCode`、文件清单，成功组另跑 Go 编译和读表。

| 输入 | 组数 | 两个工具均成功 | 拒绝 | 实际行为 |
|---|---|---|---|---|
| `validators` | 16 | 8 | 8 | index、not_default、path、range、ref、regex、set、size 各一对正反例。失败组均为 1 / 1，仍写出共 9 份 bytes |
| `loaders` | 7 | 7 | 0 | CSV、JSON、LIT、Lua、TSV、XML、YML |
| `core`、`l10n`、`smoke` | 3 | 3 | 0 | 常规、文本表与最小工程 |
| `tags_groups` | 3 | 3 | 0 | client、server、all 分别生成 2、2、3 份数据 |
| `variants` 字段变体 | 4 | 3 | 1 | 未指定、zh、en 成功。typo 退出 2 / 1 |
| `table-variants` 有默认表 | 4 | 4 | 0 | typo 也成功，Go 读得 `default-item`，选表意图错误 |
| `table-variants-tagged-only` 无默认表 | 4 | 2 | 2 | 未指定和 typo 均退出 2 / 1。zh、en 成功 |
| 合计 | 41 | 30 | 11 | 成功组共 125 个生成 Go 文件、45 份数据。11 个拒绝中 3 个结构错误没有产物 |

这里的“成功”仅统计上游进程与报告。30 组全部通过 `go test -mod=readonly -count=1`。逐组调用 `NewTables`，校验加载文件集合、每份文件只加载一次以及各缓冲区 `Remaining() == 0`。这包含那次选错表的成功回退。

初次预期把字段变体也当成可回退，实际 41 组中有 1 组与预期不符。单独换新目录复跑 `variants` 的 `default=typo`，Agent 稳定拒绝并返回 `error.def.field.variant_not_in_list`。表级回退规则不能套到字段上。

### 较大工程迁移

在 `DataTables` 隔离副本上运行。输入包含 61 个 Excel、22 个 JSON、18 个 XML 和 15 个 Lua 文件。使用 `all` 目标、资源根 `Projects/Csharp_Unity_bin` 和 `Datas/l10n/texts.json`，沿用示例的路径与本地化参数。

| 输入状态 | 结果 |
|---|---|
| 原始工程 | 4.8 生成退出 0 但日志有 3 条错误。5.2 的 schema 退出 2，指出 `Defines/test.xml` 第 53 行 `test.DemoExplicitType.x7` 的 `bigint` 已非法 |
| 只在样例副本改为 `long` | 5.2 校验与严格生成均退出 1，报相同的两条无效资源路径和一条本地化键错误。仍写出 205 个 Go 文件和 52 份数据 |
| 再修正样例中的 3 处数据 | `Datas/test/path.xlsx` 的 C4、C5 采用 C3 已存在的资源路径，`Datas/test/misc_datas/lite2.lit` 第 16 行去掉 `/apple` 前的空格。schema、校验、严格生成均成功，仍为 205 个 Go 文件、52 份数据 |

修正前后只有 `test_tbpath.bytes` 和 `test_tbdatafrommisc.bytes` 不同。修正后 52 份数据与 schema 的 `outputDataFile` 集合一致，独立 Go 工程全部读完。另逐行验证 11 条联合索引、11 条独立多索引和 5 条普通列表，联合键不存在时返回 nil。该样例的类型替换仅用于暴露下一层问题，不证明任意大数可改成 `long`。

原始副本目录摘要为 `291c317cb4a1bbabad39ce83b6f189317cf0ba13156e755b33d0d483abea79bd`。复核时按正斜杠相对路径的 Unicode 顺序排序，逐行拼接小写文件 SHA-256、两个空格、相对路径和 LF，再对 UTF-8 字节取 SHA-256。

### 变体与读表演练

重新校验三个发布包并用 7-Zip 解压到含中文、空格的全新路径。用隔离的 .NET 10 执行 Agent `capabilities`、schema、校验及严格生成。系统原有主机最高只有 .NET 9，启动时报缺少 `Microsoft.NETCore.App 10.0.0`。此项只验证手动部署，AIFD 安装器的独立验收见文首。

1. 从 `table-variants` 副本暂时移除 `ItemEn.desc` 和英文数据中的对应值，再与恢复后的输入比较。前后各生成默认、中文和英文三组，6 组 Go 测试均通过。三套生成包都改变 `ItemEn.go`，二进制仅英文 `tbitem.bytes` 改变。英文读回 `en-only-field`，中文和默认版保留原值。
2. 在另一副本把 `Data/quest.json` 的 `item_id` 改为 999。校验和严格生成均失败，仍写出三表。用正确版本的程序加载错误数据，`NewTables` 成功，`TbQuest.Get(1).ItemId` 等于 999，`TbItem.Get(999)` 返回 nil。日志能定位源文件和字段。修正后仅 `tbquest.bytes` 改变。
3. 正确的 `tbitem.bytes` 截短一字节后加载失败。另加三字节后 `NewTables` 仍成功，`Remaining()` 返回 3。读完检查、引用检查、文件散列各有独立作用。
4. 分别传 `--variant default=en --variant TbItem=zh`，schema、校验、严格生成均成功，物品表选中 zh，全局表选中 en。拼成单一值 `default=en,TbItem=zh` 则回退。把表名拼成 `TbItme` 也能成功退出，覆盖意图丢失。用参数数组和逐表断言可以拦住这两类错误。

## 复验命令和对照记录

在临时项目将 `tools.luban` 指定为 `v5.2.0` 后，v0.8.3 的 `aifd tools install --tool luban` 退出 1，找不到匹配 `Luban,.zip` 的资源。[旧版安装器](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/internal/installer/installer.go)仅解 ZIP 和 tar.gz。[当时的命令入口](https://github.com/li9chuan/aifirstdev/blob/v0.8.3/aifd-tools/cmd/aifd/main.go)的 `config check` 打印 `planned` 且退出 0，未执行校验。`config gen --target go --out ...` 透传时，5.2 拒绝 `--out`。用 `--luban` 指定本机有效程序，再以 `--` 透传真实参数，英文版代码和数据生成成功。这是对 v0.8.3 现状的验证。

主生成器 `--version` 从 stderr 打印版本且退出 1。Agent 的 `--version` 返回用法错误 3，`capabilities` 返回成功。主程序的 `--strict` 只在生成阶段添加。主生成器的 JSON 报告在 stderr，Agent 的 JSON 报告在 stdout。

以下为**上游真包命令**，适用于 PowerShell。切到 `table-variants` 目录。`$dotnet` 为隔离的 .NET 10 主机，`$agent` 和 `$generator` 指向各包同名 DLL，`$out` 为不存在的绝对路径。示例用于核对原始行为，各步骤需分别看进程返回值和结构化报告。故意测试失败写出时，也只能在一次性目录执行。

```powershell
if (Test-Path -LiteralPath $out) { throw 'Use a fresh output directory' }
$common = @('--conf', 'luban.conf', '-t', 'all', '--variant', 'default=en')
& $dotnet $agent capabilities
& $dotnet $agent schema @common
& $dotnet $agent validate @common
& $dotnet $generator @common -c go-bin -d bin `
    -x "outputCodeDir=$out/cfg" -x "outputDataDir=$out/data" `
    -x "lubanGoModule=github.com/li9chuan/aifirstdev/aifd-config/adapters/luban/bin" `
    --strict --errorFormat json
```

复跑矩阵时用前表列出的样例目录。未指定变体时去掉 `--variant` 及其值。分组用例只改 `-t`。路径校验样例追加 `-x pathValidator.rootDir=<样例目录>/assets`。本地化样例追加 `-x l10n.provider=default -x l10n.textFile.path=*@<样例目录>/Data/texts.json -x l10n.textFile.keyFieldName=key`。较大工程替换其中的资源根和文本表路径。将每个参数作为独立字符串传给进程。4.8 对照仅运行对应运行时和生成器，不传变体、`--strict` 或 `--errorFormat json`。

### Go 生成与读取

| 样例 | 实测结果 | 需防止的误判 |
|---|---|---|
| core | 两版各生成 11 个 Go 文件，3 个表文件有源码差异。3 份 bytes 逐字节相同 | `TbScore.Get(index int)` 改为 `Get(uid int32, stage int32)`，不能根据数据相同判定源码兼容 |
| MiniTemplate | 两版各生成 6 个 Go 文件，`demo_tbitem.bytes` 相同。校验通过，返回来源 `Datas/#demo.item.xlsx` | 该样例只有两行，不能代表复杂公式、多工作表或所有历史业务表 |

复验时将两版生成代码分别作为独立包，分别读取本版和对方的数据。两套样例的四种组合均通过。每次调用 `NewTables` 后核对每个缓冲区的 `Remaining() == 0`。core 中旧版 `TbScore.Get(1)` 和新版 `TbScore.Get(1, 2)` 均读出 200，新版不存在的联合键返回 nil。还比对了物品名称与全局表标题。Excel 样例逐行按 ID 比对名称、描述和数量。

迁移时要区分“取第二条”和“查指定联合键”。前者可在边界检查后从 `GetDataList()` 按位置取值，后者应传业务键。上游[新版 Go 表模板](https://github.com/focus-creative-games/luban/blob/v5.2.0/src/Luban.Golang/Templates/go-bin/table.sbn)已经改变了这一行为。

### 选表与错误结果

在 table-variants 的独立副本中，每个错误用例只改变一项输入。官方 [Agent CLI](https://github.com/focus-creative-games/luban/blob/v5.2.0/src/Luban.Agent/README.md) 报告外层结果版本 1、schema 版本 2。

| 操作 | 结果 |
|---|---|
| 不指定变体、指定 `default=zh`、指定 `default=en` | 分别选择默认、中文、英文文件。英文版 `TbItem` 的类型切到 `ItemEn`，多出 `desc`。共享的 `TbQuest` 没有变体 |
| 把默认变体写成不存在的 `typo` | `list-tables`、`schema`、`describe` 和 `validate` 全部退出 0。stderr 提示回退，schema 中 `TbItem` 变体为空，实际输入是默认文件 |
| 把 `quest.json` 中 `item_id` 改成 999 | 校验和严格生成均退出 1。Agent JSON 只返回一般校验错误，stderr 才给出 `TbQuest[1].item_id`、文件和缺失引用 |
| 将 `Global.value` 改为 `long`，在默认表中输入 9007199254740991 和 9007199254740992 | 前者成功，后者退出 1。[上游实现](https://github.com/focus-creative-games/luban/blob/v5.2.0/src/Luban.Core/Datas/DLong.cs)限制安全范围为 ±(2⁵³−1) |
| 将同一字段改为 `bigint` | 退出 2，类型非法。见[移除该类型的发布说明](https://github.com/focus-creative-games/luban/releases/tag/v5.2.0) |
| 向 Agent 传 `--strict`，或提供不存在的配置路径 | 前者退出 3，后者在本例退出 4。`--strict` 应只传给主生成器 |

### MCP 和官方 Skills

以本地 stdio 完成初始化并枚举 6 个工具。实际执行了 `list_tables`、`validate` 和 `generate`。默认查表选中 `Item`，校验附加 `--variant default=en` 成功，英文生成结果含 `desc`。断引用时 MCP 层正常返回，工具内容为 `ok=false`、`exitCode=1`。`get_schema`、`describe`、`search_docs` 仅核对接口，未逐一调用。

[官方 MCP 实现](https://github.com/focus-creative-games/luban/blob/v5.2.0/src/Luban.Mcp/Tools/LubanTools.cs)允许调用方覆盖 DLL 路径并向生成器传参数，查询接口缺少变体选择。仅固定环境变量不足以限制工具权限。[六个官方 Skills](https://github.com/focus-creative-games/luban/tree/v5.2.0/ai/skills)已核对名称和适用范围，尚未在真实 IDE 中验收。

## 验收边界

以上结果只覆盖 Windows x64 的实际运行。尚未验收其他平台运行、外部业务项目的全量表、自定义模板、真实 IDE 工作流或生产发布回滚。本次专项测试未安装全局 Skill 或注册 IDE 服务。框架发布与工具链复验见 [v0.9.0](releases/v0.9.0.md)。
