# 外部 AI 调用平台的工作流设计与实施

2026-10-27源码与交付校准：主线 `6dbd3854bbefe8582a51f0c4e06ce70cafc62744` 已含57共同工作流、9个stdio工具及完整持久意图/领域适配；805操作/737路径/2150 schema已按本次静态源码核同。下文“GitHub需求同步”是df4/51接收阶段历史，不是当前待合清单。用户后来明确部署，本机全局CLI、Claude/Codex用户级配置和兼容API/worker已留[10-27独立部署回执](../handoffs/R-1018-14-cli-mcp.md#2026-10-27-本机部署结果)；后到主线修复是否进入实际安装与运行包须另核。此处未重跑旧测试、连接宿主或探测部署，费用/unknown/采用边界不扩大。

> 当前接收以a5ef7e1d内7cce739e的后续交付为准：57共同工作流、原九stdio工具、持久tasks/原请求一次发送、受限媒体/上传导出/事件流已接；下文3ce设计与“未持久化”等保第一批历史，不当现状。实际作者与合后测试分层看[R14交接](../handoffs/R-1018-14-cli-mcp.md)，最终root同包另验；普通Run报价仍非绑定，源请求私有明文非加密，service绑定不是独立dataEpoch保证。




## 2026-10-26 GitHub 需求同步说明（历史）

本轮跨分支需求接收、编号映射与未完项见[统一交接](../handoffs/R-1021-09-requirements-from-other-computer.md)。

本次从已推送的 `origin/codex/cli-mcp-redesign-20261026` 冻结提交 `3ce5ce6289e272dadb4a8d1f5b35b57a45032020` 导入同期设计与交接。下面保留该分支记录的用户原话、实现说明和验证回执；它是任务摘要，不是完整聊天导出。用户要求沿 R-1018-14 继续深入设计与实现，具体 adapter、工具分组和后续方案属于该任务的实施选择，不另写成用户已选的新目标。

本次接收起点为主线 `df4bf8d73c73debdff127f5f4d43e8fe8f307882`，接收工作位于 `codex/requirements-reconcile-20261026`；本轮随后只读核对 fresh 主线 `51f20b1e4f0722b7e1b07b9761504d5049ee3e21`。fresh 主线已有旧版 CLI、API 目录与通用调用能力，但未含本设计文件；其 `packages/cli/src/mcp.mjs` blob 为 `e12ff93c2fd07724e127caf56e89a1c2dedfeb67`，仍无 `orafo_workflow_read`，来源分支对应 blob `04f093ff700d9d616e3c8347ce85d653edb25299` 才含该工具。本次只同步需求和文档，下面所述工作流增量的业务源码尚未随本次导入合入主线。文中“已完成”“已通过”“已推送”均指原任务分支当时的范围，不能作为当前主线、共享部署或另一实体电脑已接收的证明。本次未复跑原分支的 CLI 246 PASS / 4 原条件 SKIP、3 项 Go 纯报价测试或离线安装检查。

主线另外保有有限 WebMCP 实证：[主线文档审查交接](../handoffs/R-1024-03-doc-review-completion.md)记录普通 App 中四类只建工程与非法参数共 5 项通过，测试注入注册桥，创建会合法初始化工程图；它不证明原生浏览器 WebMCP 发现、真实 Claude/Codex 宿主或收费创作链。下文同期“没有真实兼容 WebMCP 浏览器证据”只描述该 CLI 分支的验证范围，不覆盖或撤销上述主线证据。

该次需求同步后的下一步曾为单独审阅并集成原分支业务增量；此项已由后续集成交付推进，实际合后源码验证与部署分别见固定交接。报价预览不等于批准或原子锁价，持久原意图、更多领域编排、真实宿主、发布、付费内容质量与共享部署仍按下文边界保留。费用批准、候选与采用分离、unknown 原 ID 和真实文件闸门不扩大。

来源：[冻结设计原件](https://github.com/SKYMIRRORA/orafo/blob/3ce5ce6289e272dadb4a8d1f5b35b57a45032020/docs/design/2026-10-26-cli-mcp-workflows.md)、[冻结交接原件](https://github.com/SKYMIRRORA/orafo/blob/3ce5ce6289e272dadb4a8d1f5b35b57a45032020/docs/handoffs/R-1018-14-cli-mcp.md)。

以下为同期分支正文。


需求 R-1018-14，2026-10-26（Asia/Singapore）。用户指出实现和设计不够全面，要求深入理解项目后重新设计。同目标继续，不用新编号取代原需求。

## 1. 解决什么问题

Claude、Codex 或自有代理拿到几百条 API，不等于知道该选哪条、费用是否获准、回执是否属于原任务、生成后怎样进入作品。原目录与传输层保留，本次把实际任务流程接到它们上面。

主要使用者是有平台账号与明确创作目标的外部助手。成功标准是一条任务在指定工程和分支中完成：发现真实能力，准备原请求并向人说明成本边界，明确提交，核验原 Run，读回候选，按授权采用，最后取回真实文件。只读准备、生成、采用、编辑和交付是不同动作，任何一步成功都不代替下一步。

源码核查基线为最新主线 `211864ad`。原开发目录落后主线且有其他任务修改，本轮使用独立工作树和任务分支，不覆盖其 Git、服务、数据库或媒体。历史 10 月 18 日的测试只说明当时冻结范围，不当本轮源码验收。

## 2. 系统位置与上下游

| 系统关联 | 本次约定 |
| --- | --- |
| 用处 | 降低助手在操作目录、原始 JSON、费用说明和未知结果之间反复猜测的风险，避免漏查历史任务或把无身份回执报成完成 |
| 位置 | CLI/Node 客户端/stdio MCP 是平台适配层；执行、鉴权、配额、账本和正式结果仍在 Go 服务端 |
| 上游 | 真实登录账号、project/branch、snapshot revision、来源 Asset/Take、live capabilities、已核引用、明确用户目标 |
| 下游 | 原 Run 与输入回执、未采用候选、原项目命令、指定 usage 的 Take、固定导出回执和实际文件 |
| 接入 | CLI 与 stdio MCP 共用命令定义、工作流实现和写契约校验；通用 operationId 调用作为完整 API 覆盖入口保留 |
| 验收 | 沿同一个 project/branch/runId 从准备走到结果；分页覆盖第 101 条，故障回执只读原 ID，不重 POST，不自动采用 |

不新增第二套 Job、费用批准、候选、项目快照或供应商执行器；不把本机目录变成平台业务数据库。

## 3. 四种接入不能混称一种能力

| 接入 | 当前职责 | 不能据此推断 |
| --- | --- | --- |
| CLI / Node SDK | 外部工具调用平台 API；便捷工作流处理 scope、参数和恢复 | 有源码不代表供应商、账号和渲染环境已配置 |
| stdio MCP | 与 CLI 同机运行的代理适配器；原通用五工具加工作流发现与读写入口 | 本机文件路径不会自动映射为远程助手的路径 |
| 服务端 HTTP `/mcp` | 既有项目操作及有界原回执读取，依服务端工具注册与真实身份授权 | 不因 stdio 目录完整，就宣称 HTTP MCP 也有全部生成工具 |
| 浏览器小拍 / 节点助手 / 专业岗 | 保留各自提案、报价、原 operation、来源与角色绑定 | 不将浏览器改为任意 CLI 执行器，不拿 owner 或 Access key 冒充 developer |

外部助手的自然语言规划属于调用方；平台提供可核对的能力和动作。小拍若以后复用更多工具，应复用后端领域合同，而不是在网页启动 Node 或携带供应商密钥。

## 4. 按用户任务选执行路径

| 任务 | 复用路径 | 本轮接到哪里 |
| --- | --- | --- |
| 查当前服务能做什么 | `/runtime/capabilities`、工具/技能目录、当前账号 API | 工作流发现与现有只读命令 |
| 单次普通文字/图像/声音/视频 | 原 `/runtime/runs`，已有能力与固定引用守卫 | 新准备预览、原生成命令、严格原回执核验 |
| 同批图片、需要核对已确认价格 | 既有 `/runtime/image-batches` 与 expectedQuote、固定批次/子 Run 身份 | 保留正式契约调用；不偷偷切换普通 Run 的语义 |
| 节点/个人助手提案 | 原 proposal 确认与服务端 quote 绑定 | 沿原专用接口，不由通用工具代签批准 |
| 专业岗媒体制作 | 既有 developer-agent-media policy → prepare → admit → run | 按真实 developer 会话与策略调用，不用普通生成绕过 |
| 采用、引用与局部剪辑 | 原 Take、项目命令、revision、sourceMap、lease | 候选工作流与通用命令；已有片段保留自己的 takeId |
| 成片与工程回开 | 现有时间线、固定 render plan、导出回执、原件及 ZIP 导入 | 可通过契约调用；本轮未增加高级成片编排器 |

完整 `--data` 与 `orafo_call` 继续承接当前快捷参数尚未覆盖的 provider、capability、专用上下文等字段。不能把快捷命令缺字段写成平台完全不支持，也不能在未映射等价参数时猜价。

## 5. 一条普通生成任务的协议

1. 明确 project 与 branch；没有指定 branch 时从真实 snapshot 固定默认值，不能写后再按当前默认分支解释。
2. `generate prepare` 复用原生成请求构造，保留或产生一个原 runId，读真实目标与能力。完整 JSON 同样按正式契约核对；媒体报价只覆盖可等价映射的普通单步请求，文字保留原通用默认值且不假造媒体报价。
3. 可报价的媒体读 `/billing/quote`。显示预览版本、明细、预计积分及适用范围。文字未支持此报价接口时明确 unsupported，不宣称免费；dry-run 未取报价时明确 not-requested。
4. 准备返回原 request、scope、检查时点、恢复方式和下一次显式提交参数，不发送 `/runtime/runs`、commands、采用，不占费用、不创建本机文件。
5. 调用者先保存返回的原请求和身份，明确生成时提交 `runtime run --data`。现有直接 generate 保持兼容，不能暗改成新的批准流程。
6. 返回的 Run 必须有原 id；指定的 project/branch 必须一致。缺失、错身份或畸形成功回执不能作为完成，保原 ID 并按 unknown 核对。
7. `runtime get/wait` 只查同一原 Run。成功只代表该执行成功；结果还要读回实际候选或文件。暂停、等待输入、interrupted、未知和失败分别报告。
8. 采用是下一次明确动作。选中节点候选不改既有时间线片段；跨媒体替换沿已有显式选项与用户授权。

### 报价的精确边界

普通 CreateRunRequest 没有 expectedQuote 或 quoteToken。worker 已通过 QuoteProvider、AdmitProvider/ReserveProvider 与 Meter 执行实际费用保护，不能再写“扣分未接通”。但准备时的 QuotePreview **不预留、不批准、不原子锁定执行价**，本轮输出明确 `quoteBinding: preview-only`。

逐层核对还发现原 BillingQuoteItem 规范只列四种图片 provider、15秒/两种分辨率/600字，已经落后实际 QuotePreview。本批修正式规范与生成的客户端类型，按真实动态模型、30秒和服务端支持的分辨率表达结构边界；catalog audio 的2000字结构上限不证明已有价目，默认语音600字业务守卫与 price_unavailable 继续保留。单张固定 image.reference 是 image-01 的原 Reference 路径，不能按 Seedream 多参考图数量报价；命名provider、固定首帧和多参考各自核对实际路由。

要交付“按人批准的精确价格执行”的普通 Run，需要服务端请求合同、实际派发前的同价核验与账本事务共同修改。仅在 CLI 比两次报价不能达到这一保证。已有专用图片批次和提案链保留原语义，不被本轮预览替代。

### 客户端持久意图的边界

生成准备返回可保存的原请求；需要跨进程恢复时，使用已接入的 `tasks prepare/submit/inspect/recover/list`。意图保存在当前系统用户的私有目录，fresh 核验服务地址、账号/工作室、project/branch、原请求 SHA 与目标版本。它记录原请求和本机发送事实，服务端 Run 仍是执行权威；GET not_found 不能推断此前 POST 未发生。

同一 Run 只能绑定一个本机意图；首次 POST 前原子落盘 `dispatch_claimed`，多进程竞争只允许一次发送。此后不提供自动重发或重置入口，崩溃/坏回执/unknown 用原 ID GET。私有 ACL、硬链/目录链接和文件水位均校验；真实进程强杀测试不等于物理断电证明。意图不保存凭据或批准；恢复只读，Run 终态从原服务读取，本机交付失败不重新生成。

## 6. CLI 与 MCP 共同的工具面

保留 operationId 全覆盖与原 HTTP/文件传输；增加有边界的任务入口，避免每个动作另造一份实现。

| 入口 | 允许的行为 |
| --- | --- |
| `orafo_workflows` | 离线分页发现共同命令、读写分类、参数与所需稳定身份 |
| `orafo_workflow_read` | 既有只读工作流和生成准备；报价计算的 POST 不派发模型 |
| `orafo_workflow_write` | 明确写工作流；原 Run/message/command/operation 身份必需，命令另核 correlation 身份 |
| `orafo_operations` | 保留离线分页，增加与 CLI 一致的 tag 筛选 |
| `orafo_operation_schema` / `orafo_schema` | 保留原完整模式，支持引用清单与按名获取，减少一次灌入大 schema 闭包 |
| 旧 `orafo_read/call/request` | 保留原兼容和副作用声明；原始 API 仍由调用者按其权限与合同使用 |

工作流工具不接受 auth、再启动 MCP、任意 shell、原始 API 命令或用于覆盖认证/服务地址的全局 flags。结构化 JSON 直接作为值，不将 `@file` 或 `-` 偷偷解释为宿主文件或 stdin。文件上传/下载继续走已声明本机副作用的 API 工具。

读写分类不能只按 HTTP method 判断：报价 POST 是纯预览；采用可能使用同一个 commands POST，但属于写。分类来自固定命令表，不能让调用方自行声称 readOnly。

## 7. 任务发现与恢复

`runtime list` 默认返回服务端一页及 nextCursor，不自称全部。显式 `--all` 才逐页聚合，同一 project/branch 只解析一次；支持从给定 cursor 继续。单页大小和总页数/总项数有上限，错误 cursor、循环 cursor、重复 Run、越界 scope、畸形结果均拒绝。

| 情况 | 必须做 | 不允许 |
| --- | --- | --- |
| 缺 Run id / 错 project 或 branch | 报错并返回原身份恢复方式 | 以 state:succeeded 报成功 |
| 写入断线 / 5xx / 坏成功回执 | unknown，查询原 Run/输入/命令/项目创建回执 | 自动 POST 第二次或换 ID |
| 等待超时 / MCP 取消 | 停止本次等待并保原 ID | 偷发 cancel、释放原 hold 或改 Run 状态 |
| 平台暂停 / interrupted | 原分类与 needsAttention | 统一当失败并提供无条件重生成 |
| 失败候选或无候选 | 读实际失败/结果、决定下一步 | 用本机合成 PNG/MP4 替代 |
| 下载失败、原生成已成功 | 只恢复同一产物下载 | 重新调用模型 |
| 权限/来源/版本已变 | 保原历史并重新核对相应原入口 | 复用旧批准或自动切工程/分支 |

## 8. 身份、权限与费用

- Auth token 或 Cookie 绑定配置的服务；不把工作室身份从另一台机器的 localhost 推断过来。
- 写 scope、成员角色、来源权限、开发者白名单与实际模型策略仍由原后端判断。工具描述不授予权限。
- MCP 不把凭据输出到正文、工具响应或本机产物。租约 proof 继续按原业务路径处理，不能当账号凭据误删。
- 平台取消、MCP 等待取消与供应商已派发的结算是三件事。界面或 CLI 停等不代表原费用退回。
- 接入 Claude/Codex 的配置只放可执行文件路径与私有进程环境；最初设计/适配轮未改用户全局工具配置。10-27用户明确部署后已按原授权安装用户级orafo接入，非orafo配置保持；不由此启动模型或扩费用。

## 9. 分批实施与验收

| 批次 | 具体结果 | 验收办法 | 当前边界 |
| --- | --- | --- | --- |
| 本批：共同任务入口 | 共享契约 adapter、生成准备、MCP 工作流、分页和原回执核验 | 真实 Node 进程、回环 HTTP fixture、RPC 取消、丢响应/错 scope/第101项/报价失败负例；完整 CLI 与独立安装 | 本机适配层与夹具可验证，不冒充当前共享主站或付费内容验收 |
| 持久原意图 | 私有任务目录、唯一原Run绑定、跨进程单次提交及GET恢复 | POST 后丢响应、真实进程强杀、账号切换、并发同意图与 GET not_found | 已接原请求/账号/scope/版本与SHA；不恢复批准，不证明物理断电或跨机器自动同步 |
| 领域高级工作流 | image batch、资产分块上传、专业岗、时间线/导出沿原对象接入 | 原batch/child Run、prepare/admit、分片/文件SHA、版本2–6原render回执 | 已接共同CLI/SDK/stdio；候选仍须另行明确采用，付费作品质量单列 |
| 持续事件流 | 两种SSE的有限时间/条数/字节读取，精确int64游标 | UTF8跨块、CRLF/独立CR、ID重置、撤权、无EOF、取消及四MCP入口 | 项目流为全项目durable序列；协作流为分支fresh snapshot，无历史游标，不后台重连 |
| 兼容与发布 | stdio/SDK/服务版本及能力变化 | 旧5工具回归、完整包导出与实际宿主配置 | 未 npm 发布；没有真实兼容 WebMCP 浏览器证据 |

验收数字按同一用例身份计数。测试 fixture、真实后端+本地供应商、真实付费供应商、普通页面及共享部署分别记录；不以总接口数或测试总数证明全部业务可用。

本轮执行、失败记录、提交与推送见 [固定交接](../handoffs/R-1018-14-cli-mcp.md)。

## 10. 首批落地与验收结果（历史时点）

已实现共同workflow-client adapter、generate prepare、MCP工作流发现/读写与轻量schema、strict Run回执、有界历史分页、取消等待及SDK复用约束。修复正式报价规范和单Reference计费路线，重生OpenAPI/双TS/catalog。普通Run仍没有预览价批准绑定，客户端本机持久意图库未接；部分音频菜单别名/无价模型明确拒绝，不伪造可执行报价。

已正常合入本任务树的主线6e1770fd，保留EPUB/恢复/CAS。最终CLI250项中246通过、4原条件跳过，Go纯quote/schema3项通过、0跳过；目录/外部offline安装/需求投影/数据留家/空白检查全过，42代码输入整轮摘要稳定。测试包括真实Node SDK/stdio与loopback HTTP和无供应商的Go报价，未验证实体Claude/Codex宿主、真实收费内容或共享部署；没有把本轮未跑的完整Web/Go仓记作通过。具体命令和原失败/复验见固定交接。

## 11. 余项完成与最终交付

用户明确要求全部完成后再结束，沿同一 R-1018-14 继续。已实现上表的持久意图、领域工作流及持续事件读取，中央命令表同时驱动 CLI 离线发现、SDK 与 stdio MCP，工具注解区分纯读取、服务端写入和本机文件副作用。原五个 API 工具保持兼容；全部原操作的具体合同仍可单独发现和调用。

图片批次只接受同卡 2–4 张普通图，最终 ExpectedQuote 绑定整批并由原后端再核；accepted 表示准入。专业岗先读取真实 policy，prepare 持久化原准备但不建 Run，get 可恢复原可 admit 计划；admit 只使用原 input/quote digest，不转通用 Run。上传核原文件和每片 SHA，失联先 get 原 upload ID，明确 resume 仅补未确认片；完成仍是候选。

固定导出使用原 timeline plan、版本 2–6、export ID 和 planDigest；下载核原 Asset 长度/SHA，字幕仅版本 2–5。项目 ZIP/JSON/SRT/VTT 导出是当前一致快照，与固定历史 render 分开。服务端最近 200 条上传列表明确保留覆盖范围，已知原 ID 可直接恢复。SSE 有界窗口不自称完整历史。

最终验证按合后同源 Windows/Linux、独占 PostgreSQL 后端、隔离 API/worker 与本地模拟供应商两条 CLI/MCP live、独立 offline 包分别记录。源码和普通本机适配交付不代替真实付费作品品质、实体 Claude/Codex 宿主或共享部署；结果、原失败、资源清理与 Git 回执统一写入原固定交接。

最终同源结果：805操作/737路径/2150schema、57共同工作流；Windows368通过/4条件跳过，Linux369通过/3条件跳过，两条独占真实CLI/MCP live均通过且零跳过，372个不同CLI用例各在适用环境实跑。合主线后138Go后端零失败/跳过，独立offline包/合同/进度/数据留家全过。详细源摘要、原失败和资源清理见固定交接；普通本机适配与付费品质/共享部署分列。
