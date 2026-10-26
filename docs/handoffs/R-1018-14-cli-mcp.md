# R-1018-14 CLI / MCP 工作流接续

> 代码接收进度：本轮已按最新主线组合接入e4321552→99ee7587，保6137d4ac后到页面/交付和原harness/G5；root实际246CLI/4原skip、Go报价/类型及805合同检查通过。下面“51仍未合”等是接收起点历史，最终主线发布/同包验证另留回执；真实宿主/原意图持久化/npm发布/收费品质/共享部署仍未因此完成。


## 2026-10-26 GitHub 需求同步说明

本轮跨分支需求接收、编号映射与未完项见[统一交接](R-1021-09-requirements-from-other-computer.md)。

本次从已推送的 `origin/codex/cli-mcp-redesign-20261026` 冻结提交 `3ce5ce6289e272dadb4a8d1f5b35b57a45032020` 导入同期设计与交接。下面保留该分支记录的用户原话、实现说明和验证回执；它是任务摘要，不是完整聊天导出。用户要求沿 R-1018-14 继续深入设计与实现，具体 adapter、工具分组和后续方案属于该任务的实施选择，不另写成用户已选的新目标。

本次接收起点为主线 `df4bf8d73c73debdff127f5f4d43e8fe8f307882`，接收工作位于 `codex/requirements-reconcile-20261026`；本轮随后只读核对 fresh 主线 `51f20b1e4f0722b7e1b07b9761504d5049ee3e21`。fresh 主线已有旧版 CLI、API 目录与通用调用能力，但未含本设计文件；其 `packages/cli/src/mcp.mjs` blob 为 `e12ff93c2fd07724e127caf56e89a1c2dedfeb67`，仍无 `orafo_workflow_read`，来源分支对应 blob `04f093ff700d9d616e3c8347ce85d653edb25299` 才含该工具。本次只同步需求和文档，下面所述工作流增量的业务源码尚未随本次导入合入主线。文中“已完成”“已通过”“已推送”均指原任务分支当时的范围，不能作为当前主线、共享部署或另一实体电脑已接收的证明。本次未复跑原分支的 CLI 246 PASS / 4 原条件 SKIP、3 项 Go 纯报价测试或离线安装检查。

主线另外保有有限 WebMCP 实证：[主线文档审查交接](R-1024-03-doc-review-completion.md)记录普通 App 中四类只建工程与非法参数共 5 项通过，测试注入注册桥，创建会合法初始化工程图；它不证明原生浏览器 WebMCP 发现、真实 Claude/Codex 宿主或收费创作链。下文同期“没有真实兼容 WebMCP 浏览器证据”只描述该 CLI 分支的验证范围，不覆盖或撤销上述主线证据。

下一步应单独审阅并集成原分支业务增量，再按实际合后源码验证。报价预览不等于批准或原子锁价，持久原意图、更多领域编排、真实宿主、发布、付费内容质量与共享部署仍按下文边界保留。费用批准、候选与采用分离、unknown 原 ID 和真实文件闸门不扩大。

来源：[冻结设计原件](https://github.com/SKYMIRRORA/orafo/blob/3ce5ce6289e272dadb4a8d1f5b35b57a45032020/docs/design/2026-10-26-cli-mcp-workflows.md)、[冻结交接原件](https://github.com/SKYMIRRORA/orafo/blob/3ce5ce6289e272dadb4a8d1f5b35b57a45032020/docs/handoffs/R-1018-14-cli-mcp.md)。

以下为同期分支正文。


## 任务与分工

- 需求与来源：R-1018-14，同一聊天用户原话「实现 设计 不够全面 深入理解项目后好好设计」。2026-10-26 Asia/Singapore 摘要；不是全文聊天同步。
- 目标：从已注册 API 覆盖推进到外部 AI 实际可理解、可执行、可核对的任务流程；不把原18日冻结测试扩大为当前源码通过。
- 系统位置与六项关联：[本轮设计](../design/2026-10-26-cli-mcp-workflows.md)。
- 工具/工作树：Codex 主代理与三个代码审查/实施子任务；独立 `codex/cli-mcp-redesign-20261026`，基线 `211864ada1bcba59a8936eb841b6970f2b79065f`。
- 原目录 master 落后且有46项 tracked修改，未拉取覆盖、切分支、提交或启停其服务。现行主仓 GitHub origin；未操作 Gitee。
- 文件分工：工作流/原回执/分页；MCP与其测试；生成准备模块/测试三组分别修改。公共 adapter、命令定义、说明/台账/生成进度和 Git 由根串行处理。
- 未授权与未验：不调用付费供应商、不共享部署，不改变账本/报价批准、候选采用、首帧与 unknown 原ID门禁；不改全局 Claude/Codex 配置。

## 当前进展

本轮设计按当前后端分清普通Run报价预览、图片批次核价准入、专业岗开发者权限和两套MCP。已复现缺Run身份的 succeeded 回执被误报成功，已核任务列表只取首100条；已完成对应修复与共享工作流实施。目录基线803操作/735路径/2126schema仅代表可发现契约。

## 验证

| 项目 | 范围 | 结果 |
| --- | --- | --- |
| 最新主线与原目录差异 | GitHub fetch / 当前现场只读 | 已核；独立树建立，原现场保留 |
| 依赖 | 新树CLI workspace独立安装 | 首次完整安装ECONNRESET、离线缺缓存均保留；有界在线重试成功，未改锁文件；未安装/验证完整Web依赖 |
| 适配层与故障负例 | `npm.cmd run test:cli` | 250项：246 PASS/0FAIL/4原条件SKIP（2 POSIX、2 live opt-in）；不沿用历史通过替换本轮skip |
| 规范、独立打包、进度与数据留家 | catalog/package/features/data-home/whitespace | 六命令最终全0，42个代码/测试/生成物输入SHA前后稳定；803操作/735路径/2126schema，0补项/未注册；仓库外offline安装16文件包与9 MCP工具/新SDK exports通过 |
| 真实Go纯报价与规范 | 精确3个TestBillingQuote，`-count=1 -json` | 3 PASS/0FAIL/0SKIP，无DB/供应商调用；默认600、catalog无价拒绝及单Reference路线保持 |
| 生成物 | Go contracts、openapi-typescript7.13.0、catalog生成器 | 后端OpenAPI/双TS/离线目录均重新生成；双TS仅BillingQuoteItem语义变化 |
| 真实付费/共享服务/实体跨宿主 | 本轮未调用/未部署 | 未验 |

## 下一个接手者

先核本分支/交付提交、当前主线及源码差异，再看本设计与测试。普通Run预览报价不是精确价目批准；本机持久意图与更多领域编排仍是下一批，不能因9个stdio工具或803个操作自动升档。未知沿原 Run/operation，不自动换ID重派。

## 提交与交付

源码/设计/规则/生成进度仅纳入本任务明确路径；evidence、node_modules、私有配置和媒体留本机。首批实现提交 `7ae4541e`；合并最新主线后的源码/规范及验证已完成，任务分支推送回读另见末尾交付回执。主分支与共享部署没有由本任务切换。

## 本轮实际失败与复验

初轮catalog runtime指纹在未改后端业务的基线已过期，整CLI233/1fail/4skip；真实生成器重生，不改指纹断言。普通模型被旧quote enum拒绝、pinned image错误参考计费先红后修，证据在 `.local/cli-redesign-checks/`。SDK预包装client会穿透per-call dryRun经独立复现后改WeakMap展开合并，7专项通过。fixture缺objectIds、fake模型/配置、错误contract错误码等均修为真实合同，不放宽oracle。

离线包检查先因npm metadata/fast-uri3.1.9 tar缺缓存失败；明确从npm registry补缓存后保留offline检查，最后全六项通过。原日志分别保留 `.local/cli-mcp-redesign/verification-1793001926639`、`verification-1793002327531`，最终全绿及源摘要在 `verification-1793002553952`。本机产物和日志不随Git同步，结论保存在本交接。

原目录未覆盖，主线期间另外推进6提交（含EPUB/恢复功能），后续按正常merge保留并重新生成/验证；不能把初轮冻结树结果写成后来整仓已验。未跑完整Web/Go仓回归、实体Claude/Codex宿主或真实收费供应商，未共享部署；本批CLI/MCP适配层与纯报价测试不升级这些边界。

## 合最新主线的最终复验

2026-10-26，普通merge保留主线 `6e1770fd` 的EPUB/原恢复/entity CAS全部源码及双方规则记录；foundation操作目录只覆盖本任务D-BASE-112/113/114，保其他上游条目。生成投影和catalog从合后权威源重生，不用整文件ours/theirs冒验收。最终803操作/735路径/**2129schema**、0补项/未注册；双TS也从同一OpenAPI重生。

最终六命令全退出0：test:cli为250项（246PASS/0FAIL/4原条件skip）、catalog-check、仓库外offline package、features-check、home-data-check、diff-check。42代码/测试/生成输入在整轮前后SHA一致，摘要`696453f325216734eda3f8e1b9d7de7d550563a2af6d6f552854228c6771247b`；原始日志在本机`.local/cli-mcp-redesign/verification-1793003488071`。合后Go三项纯报价/规范也3PASS/0skip，日志`.local/cli-mcp-redesign/go-quote-merged.jsonl`。未重跑上游全部Web/Go业务，不将原项目部署回执归因本任务；原2041脏目录、进程、账本/未知与所有媒体原件保持。

音频菜单ID与上游模型名并非总相同，本准备器只在可唯一等价映射并有价时提供预览，不宣称全部音频菜单已可报价。本机持久意图库、高级领域编排和实体宿主/真实付费质量仍在原边界。

## GitHub交付回执

2026-10-26（Asia/Singapore）：首批实现7ae4541e与合最新主线的实现提交4ead2930b6091bb205f883bb3dcf1b5dee455304已实际推送origin的codex/cli-mcp-redesign-20261026，git ls-remote回读同SHA。该提交含主线6e1770fd并保留双方功能；本次仅推任务分支，未推master、未部署共享主站。后续这条文字回执的提交号按git log读取，不改写已推历史。

原目录2041f1a5及其WIP/本机媒体、依赖、证据未纳入此推送；本任务树tracked/暂存清洁，仅evidence本机产物未跟踪，按数据留家规范不入库。接手工具先读本固定交接、现行R-1018-14与本任务分支，实体Claude/Codex宿主、真实付费、客户端持久意图及高级编排边界不由Git推送解除。
