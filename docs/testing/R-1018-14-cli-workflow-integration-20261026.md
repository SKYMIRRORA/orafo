# R-1018-14 CLI/MCP 工作流独立整合验收

2026-10-26。基线为主线 `51f20b1e4f0722b7e1b07b9761504d5049ee3e21`，冻结来源为 `origin/codex/cli-mcp-redesign-20261026` 的 `3ce5ce6289e272dadb4a8d1f5b35b57a45032020`；后者是唯一包含该来源提交的已知 ref，没有 `cli-mcp-workflow-20261026` 别名。独立分支 `codex/cli-workflow-integration-20261026`，工作树为 `C:/Users/qianye/.codex/worktrees/cli-workflow-integration-20261026/orafo`。

本分支只整合 20 个业务、测试与 CLI 包内说明文件，并从合后 Go 源重生 OpenAPI、双 TypeScript 和 CLI 目录共 4 个文件。来源分支的旧集中台账、全局入口、投影与 OpenWolf 文件均不整份带入。根任务另行同步现行设计、原话与固定交接；本回执不另建进度真相。

业务增量为共享 CLI/stdio 工作流 adapter、只读生成准备、严格原 Run/范围回执、受限历史分页、工作流读写工具及轻量 schema 发现。后端只修已有 BillingQuoteItem 的结构描述，不改运行计费。包说明的三处冲突已保留主线 Meter、预算非货币保证与受限固定 RenderPlan 边界，再补普通 Run preview-only、新准备入口及本批未新增高级成片编排器。

| 本轮合后验证 | 实际结果 |
| --- | --- |
| CLI 全 19 个测试文件 | 250 项，246 PASS、0 FAIL、4 原条件 SKIP；明确关闭 live opt-in |
| Go 精确 3 个 TestBillingQuote | 3 PASS、0 FAIL、0 SKIP；纯报价/schema，不连接数据库或供应商 |
| 完整 Web 类型检查 | exit 0 |
| Go contracts / 双 TypeScript | 固定 Go 1.26.4、openapi-typescript 7.10.1，均 exit 0；双类型文件逐字节相同 |
| 真实 Go 路由目录重生及检查 | 804 operations、736 paths、2139 schemas；0 补录/未注册操作，`--check` exit 0 |
| 仓库外离线包 | 16 文件、9 个 MCP 工具和共享 SDK 导出通过；`generationRequests=0` |
| 最终输入及暂存 | 24 个代码/测试/生成/包说明文件的冻结 SHA256 无漂移；按清单显式暂存，再核数据留家、冲突与空白 |

原始日志、24 文件 SHA256、冲突处理和完整过程报告留在本机 ignored `.local/cli-workflow-integration/`。离线包检查只在 ignored helper 中将原脚本的 task root 和证据输出改到本树，检查逻辑与临时目录删除前的绝对路径断言保持，未覆盖 10-18 历史证据。首次默认 PATH 找不到 Go 的两次 ENOENT 留证；随后核实绝对工具路径并仅补子进程 PATH，真实生成与纯测试通过。依赖仅复用同 package-lock 的本机 junction，未安装全局工具或改全局环境。

普通 Run 报价仍只是预览，不预留、不批准、不原子锁价；服务端既有准入与 Meter 保持。准备不生成、不采用，取消等待不取消平台 Run，unknown 沿原身份查询，不自动重派。主线已有 harness、manual WebMCP 与受限媒体实现未被旧来源覆盖。本树没有 `.codegraph/`，按条件跳过，没有新建索引。

4 个原跳过为 2 个 POSIX 和 2 个 opt-in live。跨进程/跨机私有持久原意图、更多领域编排、真实 Claude/Codex 宿主、npm 发布、真实付费内容品质、共享部署和另一实体电脑接收仍未完成或未验；上述专项不当全 Go/Web 业务回归。后续若再合其他 runtime 源，需按最终源码重建目录 fingerprint 并复验，不能套用本冻结摘要。本分支不推主线、不操作根活动树、原部署树或既有合并，不新增模型调用、费用、采用或服务操作；交付提交号以 Git 历史为准。
