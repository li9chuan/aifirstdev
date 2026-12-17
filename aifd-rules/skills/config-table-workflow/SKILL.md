---
name: config-table-workflow
description: 处理配置表、Luban、cfgtable 适配和 aifd-config 工作流时使用。适用于配置真相源、typed bundle、loader、validator、manifest diff、热更、业务生成配置边界和配置读取规则。
---

# 配置表与 Luban 工作流

这个 skill 处理配置工作流和配置真相，不替代具体 feature 规则。

## 文件归属

- 框架配置抽象放在 `aifd-config`。
- 框架示例配置可以放在 `aifd-examples/<example>`。
- 真实 Luban 工程、Excel、生成 cfgtable 和业务配置校验留在业务项目。
- `aifd-contracts`、`aifd-runtime`、`aifd-rpc` 不直接沉淀具体业务表结构。

## 读取与适配

- 已知表名时，先确认表入口、row type、key 类型和读取 API。
- 不知道表名时，先从业务概念定位 domain 关键词，再找入口和生成类型。
- 业务项目构建自己的 typed config bundle，例如 `*cfg.Tables` 或业务 `ConfigBundle`，再交给 `aifd-config` 管理生命周期。
- `aifd-config` 不要求也不接收 cfgtable 到通用 row/table 中间结构的全量映射。
- 运行期读取 API 应放在拥有 feature 的模块中，不散落直接读生成表。

## 校验与热更

- 热更使用 prepare-then-commit：校验和派生索引/视图全部成功后再发布。
- cfgtable 与派生索引需要强一致时，应放入同一个业务 typed bundle，在发布前一起构建完成。
- normalize、remap、补默认值和派生索引构建属于 loader/builder；validator 和 prepare hook 只读检查 bundle。
- 失败时保留旧 bundle，不发布半热更状态。
- 调用 Reload 后同时检查 error、Applied 和 Issues；validator 拒绝可以返回 nil error 与 Applied=false。宿主串行触发热更，Apply 不承载可失败的外部工作。
- 必填字段、唯一键、引用完整性和派生索引在 validator 中集中表达。
- 配置值不应重复写入协议或存盘，除非存在明确冻结、隐藏或性能原因。

## 工作流

1. 判定配置源属于框架、示例还是业务项目。
2. 找到表入口、key、row type、索引和使用方。
3. 明确哪些值是配置真相，哪些是运行期状态。
4. 补充 bundle builder、loader、validator、manifest 或热更联动。
5. 用 memory/json adapter 覆盖配置测试；真实 Luban 适配在业务项目验证。

## Luban 5.2.0 项目

- 只用项目精确锁和已校验的生成器、Agent CLI。安装、变体示例与支持的参数见[工具说明](../../../docs/luban-5-design.md)。外部项目使用实际锁定的 AIFD 版本对应的命令。
- 先用 `config schema --json` 确认目标、表全名、实际变体、类型、索引及源文件，再编辑表定义和源数据。全局变体对每张必须切换的表指定 `--expect-table`。不要根据进程成功或变体警告推断实际选择。
- `config check` 与 `config gen` 用同一组参数。只有进程、结构化报告与选表断言全部成功才能交付。生成到新目录，检查清单及共享表差异，失败输出不得发布。
- 在业务项目编译调用方，用真实 `NewTables` 加载清单内所有表，逐个检查 `Remaining() == 0`，另验外键、联合键、多索引、列表位置和关键值。加载成功仍可能存在断引用。结构或读取接口改变时整体发布程序与数据，不能仅替换表数据。

## 相关文档

- [skills 索引](../README.md)
- [Config 模块用法](../../../aifd-config/README.md)
- [生成工具与命令状态](../../../aifd-tools/README.md)
