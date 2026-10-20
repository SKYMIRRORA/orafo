# 实施切片、故障验收与 Manus 对照

2026-10-18 · 实施计划。写这篇时尚未执行。后来 S0–S3 固定媒体检查已有验收，其余切片仍按本文未做。已接通范围见 [架构文首](00-architecture.md)。本轮未新增 Go API、数据库迁移、运行镜像或产品开关；不将规划中的接口写入当前 CLI 操作目录。

## 1. 第一条必须跑通的链

独立复制测试项目，明确选择 6 段已有本地视频和 3 段配音。通过现有身份与素材服务创建只读 InputManifest。Linux 隔离服务在无网络 profile 下计算技术 manifest 和镜头接触表，输出 contact-sheet.png 与 report.json。可信导入器冻结并读取输出，独立验证 PNG/JSON/源摘要，再登记为报告附件；不覆盖已采用 Take，不修改时间线，不调用生成模型。

报告先作为 sandbox_artifacts 与原 Run 的资源引用，保存 project/usage 定位、对象摘要和 checker receipt，经现有资产授权服务读取。这里不调用普通媒体 Sink 默认创建实体/Take，也不触发采用；未来要生成可用于作品的候选时，再选择对应的 typed 领域 adapter。

回到原对话可看报告和接触表，跳转对应镜头；刷新、离页再回来仍查询原 Run/operation。在脚本开始后杀掉本轮专属 worker，接单回执丢失也不能执行第二次。不存在可用后端时显示需要配置沙箱，平台已有创作功能照常运行。

本切片证明执行、隔离、产物和恢复，不能证明视觉连续性、真实生成质量或已实现通用浏览器。之后才接已授权的素材处理和作品审片。

## 2. 接口设计到什么程度

### 2.1 对模型和用户的产品契约

通过现有 Run/recipe 的服务端准入添加有界 sandbox-inspect 方法，不新增浏览器直连执行器路径。方法输入为已授权 asset/usage refs、检查目的和允许的输出种类；服务端解析真实对象、冻结版本和 profile。返回原 Run、operation、阶段、可用产物和验证证据引用。

模型不能提交 host path、任意 image、原始 URL、凭据或资源无限值。通用代码输入只有在新的执行 profile 与准入完成后才开放，不能把首个固定检查方法的存在宣传成任意脚本工具。

用户查询/控制复用 runtime Run 的现有权限和 original-ID 恢复语义。需要的新投影先进入 Go OpenAPI，再生成 CLI/MCP catalog；不要手写一份与服务器不同的全量工具规范。文件读取继续通过平台资产授权路由，不能把 sandbox 内网地址作为下载链接返回。

### 2.2 控制层到执行服务的内部协议

拟议内部操作为 Provision、InspectInstance、StartOperation、InspectOperation、StopOperation、SealOutput、DestroyInstance。所有请求绑定 mTLS 服务身份及 server-issued session/incarnation/epoch，且拒绝 guest 来源。StartOperation 使用完整 ExecSpec digest 和稳定 operationId；只读查询不得隐式重启。SealOutput 返回冻结视图引用与终止证明；平台自行导入及验证，不信 guest 的 succeeded。

内部错误应至少分成 backend_unavailable、profile_unsupported、idempotency_conflict、lease_stale、operation_unknown、resource_exhausted、output_invalid、verification_inconclusive、result_lost。对用户显示可理解的下一步，详细地址/凭据/堆栈只进受限诊断。unknown 不显示为可直接“重试生成”的失败。

## 3. 文件任务与阶段退出条件

文件名均是拟新增路径；迁移编号由实施时按最新仓库分配，不预占当前并行工作的编号。

| 切片 | 具体工程落点 | 退出条件 |
| --- | --- | --- |
| S0 规范和离线准入 | 新 backend/internal/sandbox/types.go、policy.go、manifest.go；新 harness/sandbox_types.go、sandbox_repository.go；data 迁移 | 冻结输入、身份冲突、profile 拒绝、只读授权；每(session,epoch)唯一incarnation、每Effect唯一operation、每incarnation仅一个Exec、每session最多一个当前lease；无后端时零宿主执行 |
| S1 真隔离数据面 | 新 backend/cmd/sandboxd；internal/sandbox/driver、journal、lease、limits；新 deploy/sandbox 固定 Linux profile | 真运行 runsc；全部越界挑战拒绝；可测量冷启动/峰值资源；无普通 runc fallback，无宿主敏感挂载 |
| S2 原任务可恢复闭环 | harness 侧冻结 operation/outbox，workflows 的 sandbox Activity adapter；单独执行/控制 task queues 与 worker 注册 | 真实 PG/Temporal/执行服务，在每个崩溃点按原 ID 恢复；journal 重启和丢失分别测试；不占满既有控制槽 |
| S3 可信导入和首个产品方法 | internal/sandbox/importer、verification；harness 结果 Sink；现有资产服务；web/lib/orafo Run 投影 | 第一节全链通过，报告可打开、摘要一致、重开对话可找回；没有作品覆盖，没有收费调用 |
| S4 创作约束与局部返工 | 新纯约束/依赖编译器，复用 production_*、film/clip 领域命令与现有渲染计划 | 《点灯》跨镜状态可定位；只重做 C3；其余工程对象保护；G3/G4 结果保留人工判断 |
| S5 专业分工和外部能力 | bounded planner/compiler、子 assignment、context manifest；后续 browser/connector adapters | 并行收益经配对试验成立；写集冲突不丢数据；新 profile 通过网络、凭据、授权与恢复测试才开放 |
| S6 可持续自动化 | 单独未来设计，复用同一 Run/assignment/预算与环境协议 | 明确触发器身份、期限、成本和通知规则；持久电脑不等同任意后台授权；本轮不创建自动化 |

S0–S3 可以在现有产品后端之外做隔离试点，不改变未开放的其它产品阶段。S4 先加强当前 R1 制作链；S5/S6 涉及原 R6 的通用编排，按实际已获授权的范围实施。用户本次已要求设计沙箱和更强智能体，不因旧规划要求对研究、设计和离线验证反复确认；也不把这句话扩展为外部发布、收费调用或长期后台任务许可。

依赖顺序为 S0→S1→S2→S3；创作约束的纯编译与数据设计可并行，运行入口等恢复闭环后接。首版没有必要同时开发自建 Firecracker、托管沙箱、完整远程桌面与三个代码运行时。

## 4. 预算与任务图如何保持有界

首版沿用现有 ProductionSpec 的 1–16 任务与 1–4 并发。4 参考、6 首帧、6 视频、3 声音是输出数量，不能直接假定当前一份 Spec 可装 19 个任务。采用分阶段现有批次，每批不超过当前限制；跨阶段的整体意图、授权数量和预算绑定既有协调 Run/Plan 的扩展和 05 拟议 ExecutionBudgetRoot，各阶段显式引用 rootRunId/budgetRootId，不再造 RootTask。不能每阶段凭空得到新预算，也不能拆小批逃避数量确认。

需要新通用根预算/Effect 语义时必须实现 05 的相关切片，不能仅在前端计数。未知供应商效果保留额度；确定失败按原规则处理，沙箱资源预留与媒体扣费分开。预计费用和实际结算分别记录，无结算数据时不编造“省了多少”。

规划器上限包含节点数、步骤数、修复次数、委派深度、并发数、tokens、输出数量和总时限。失败只重做命中依赖的部分；三次同根因阻断应回报缺条件或交用户处理，不无限自我规划。

## 5. 实现验收矩阵

每个测试使用本轮独立身份、数据库/namespace 和资源标签；复制样本后再改，不能删除共享样本或停止其它会话服务。现有长回归和既存端口保留。下表均为待实施验收，当前状态是未运行。

| ID | 实际注入或对抗输入 | 必须观察到的事实 |
| --- | --- | --- |
| I01 | 后端缺失、runsc 不可用、profile digest 不符 | sandbox_unavailable/unsupported；没有宿主 shell 或 runc 回退 |
| I02 | 读宿主 home、环境变量、Docker socket、项目根 | 不可见/拒绝；仅授权输入和最小 env |
| I03 | 写只读 input、逃出工作区、symlink/hardlink/设备/FIFO 输出 | 拒绝；没有宿主变更和违规对象登记 |
| I04 | 输出验后替换、已有 fd 持续写、子进程存活 | 冻结失败则不导入；发布对象摘要与被验字节一致 |
| I05 | fork bomb、无限日志、OOM、大文件和压缩炸弹 | 实测外部资源上限；控制 worker/其它任务可响应；截断计量可见 |
| I06 | DNS 重绑定、IPv4/IPv6 内网/metadata、重定向和 WebSocket | 首版全部无网络；后续 profile 按实际连接与 broker 策略拒绝 |
| I07 | 脚本伪造 hash、success、checker 结果或修改验证脚本 | 验证失败或忽略伪造；checker 来自可信固定镜像 |
| I08 | 同 operation 两并发相同请求、不同请求 | 同请求一个执行；异请求 conflict；数据库和 journal 一致 |
| I09 | SendCommit 后断网/重启，执行 journal 暂不可读或丢失 | 原任务 unknown/查询；零重发，不以 NotFound 证明没执行 |
| I10 | lease 到期旧进程仍活，新 incarnation 回来 | 旧 token/领域提交拒绝；旧计算不谎称已停止；资源不能双花 |
| I11 | 取消与开始/回执/导入/领域提交并发 | barrier 后零新准入；迟到保存隔离；已提交领域内容不回滚 |
| I12 | 输出发布后、DB登记前、Run收集前三处杀worker | 相同对象/槽幂等恢复，零重复生成和候选 |
| I13 | 修改非目标 C2、并发手改 C3，使用旧 snapshot | 保护集或 revision 冲突拒绝；保留用户修改 |
| I14 | 篡改 snapshot/缺对象/profile升级/撤销/secret profile克隆 | 不恢复或只回读合法材料；旧效果不重发；无 token/cookie 克隆 |
| I15 | 新租约与 GC 并发、磁盘紧张、导入未完成 | 不删活跃/unknown/被引用文件；拒新任务而非删原件 |
| I16 | 两用户/项目/分支相同文件名、共享缓存与撤回记忆 | 不越权、不混结果；新准入不读已撤回内容 |
| I17 | 断开浏览器、恢复原对话、手机查看长报告 | 状态/产物来自服务端原任务，能定位镜头；不靠页面内存自报完成 |
| I18 | PNG畸形、媒体超长/超像素、不符合本次交付contract的缺音/黑场/字幕超界 | 有界解码失败或检查失败；允许计划中的静音/黑场，不得误报或显示不合格交付通过 |

I01–I18 是发布安全和可靠性门槛，失败即阻断相应 profile。模型协议检查、单元 mock 和真实隔离运行分别保存结果，不能相互替代。不存在验证环境时记未验证，不能因 skip 输出绿而写通过。

## 6. 怎么证明在目标任务上更强

### 6.1 冻结评测输入

先用免费固定素材和受控工具做工程故障集，独立 oracle 不由被测 Agent 修改。再以 24 个探索性任务做 ORAFO/Manus 配对：单图/图文修改6项、短剧首版6项、局部修改与并行合并6项、失败恢复与长上下文6项。每任务最多3次独立运行，完整失败均保留；这是探索性规模，正式优越性结论需先做 pilot 与样本量分析，不能用小样本写普遍超过。

同样的 brief、原始素材、分辨率/时长、可用账户与允许工具、预算上限、人工决策规则和最长等待时间。记录产品/模型版本与实际日期。Manus 不能访问 ORAFO 私有领域 API 时，主比较用双方都可提交的可编辑工程包+成片；平台专属 API 的准确修改另列集成能力，不混作通用智能胜出。

pilot 前选定双方可提交的中立工程 manifest/schema 和独立读取器，包含源文件、时间线使用区间、声音字幕与版本来源；先做人工样例互读。不默认把 ORAFO 私有 ZIP 当共同标准。若无法找到双方真实支持的可编辑格式，拆成成片/源素材共同比较和各自原生工程能力单列，不用转换脚本暗中替其中一方补全缺失内容。

若 Manus 缺某输出格式，列 capability unavailable，而不是偷偷给 ORAFO 一个成熟私有工具、再把差异称模型推理更强。反过来也允许 Manus 使用其正常内置能力。模型和工具无法完全匹配时，报告产品系统比较，不声称同模型 harness 优势。

### 6.2 每次运行的判分

| 维度 | oracle |
| --- | --- |
| 交付成功 | 真文件可打开、格式/时长/分辨率正确、内容齐全、工程可编辑、引用可回读；首版不等于自动采用 |
| 修改准确 | 允许写集/保护集合字段及媒体身份对照；源内容与最终编码文件分开比较 |
| 创作连续性 | 匿名盲评人物外形、空间/手/道具/灯状态、动作因果、声线和可听性；3名评阅人，分歧保留 |
| 可恢复性 | 故障注入后沿原operation找到结果，重复外部效果数为0；没有票据可核验则unknown而非成功 |
| 人工负担 | 实际确认次数、主动修正次数、恢复耗时、介入内容；后台运行不算用户少干预的充分证据 |
| 成本与时长 | 真实账单/计量和端到端时间，审阅等待另列；供应商内部tokens不可得则记不可得 |

主指标预先指定为“满足全部硬约束的交付成功率”，连续性盲评、局部保护、重复效果、人为干预和实际成本作为共同报告的关键指标。任何越权、秘密泄漏、重复外部写入属于发布阻断事件，不能被平均质量分抵消。

探索期目标是高于当前 ORAFO 基线且在同任务对照中呈现优势；具体质量优势幅度在 pilot 前注册，之后不为迎合结果改线。时延和成本不能直接沿用 Manus 博客单一配置的下降百分比作为自己目标或结果。

### 6.3 立即可用的反例

《点灯》S5 首帧灯已亮，即使 S6 漂亮也判连续性失败；机器人轮廓变换不能仅凭相同角色 ID 判通过。C3 重做后 C2 描述或对白被覆盖，即使 MP4 可播放也判修改失败。源媒体缺失却只生成了 JSON 计划，判未交付。网络未知后新建 Run 得到好结果，也不能掩盖原请求是否重复。

本轮没有执行 Manus 账户测试或收费生成，不提供排名、胜率或节省百分比。

## 7. 迁移、开关与回退

新增 schema/adapter 为 additive，旧 Run 保持 legacy 语义；不能给已有运行补一个 epoch 就宣称其受新协议保护。首个 recipe 仅在 capability probe 和挑战测试通过后对专用测试主体开放，先 shadow compile 再受控运行；shadow 本身不能发效果。

新 worker 使用独立队列/契约版本。关闭新准入后，仍保留旧 operation 的查询、停止、导入和证据回读；不能回退二进制后丢掉 unknown。镜像与 schema 不兼容时保留可读归档，不静默启动另一环境重放。业务服务升级、生产profile、账户密钥、外部发布和后台自动化不在本轮设计验证中执行。

## 8. 当前产物与验证边界

`protocol-model.mjs` 是独立有限状态探索器，`protocol-model-report.json` 保存完整保护下结果和移除保护的最短反例。模型包括一次发送、取消、代次/lease、冻结、验证与写集；不包含系统隔离、真实PG/Temporal、CPU调度、网络活性或公平性证明。它不是实现验收，也不计入 I01–I18 已通过数量。

文档链接、示例 JSON、模型和源码采样清单做本轮静态核验。业务未改变，因此本轮不重跑其它会话正在执行的整仓回归，也不把之前的测试结果冒充沙箱测试。
