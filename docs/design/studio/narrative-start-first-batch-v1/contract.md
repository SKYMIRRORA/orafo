# 从一句话建立可编辑故事与镜头建议

状态：供 Root 与实现负责人审阅的首批合同，尚未实现、未登记需求状态。2026-10-04。

## 1. 首批交付与后续边界

用户输入一句话，得到可修改的梗概、场次和镜头建议；用户确认选定内容后，写入现有剧本、场次、镜头与覆盖关联。返回同一项目可继续编辑，镜头可进入已有素材制作、候选比较、采用和时间线入口。

本批完成后的准确表述为“已完成叙事起稿与结构化落地”。首部动画完整闭环仍包括角色/场景定向与试样、真实镜头/配音制作、音画编排、整段观看、局部重做和真实交付。这些仍是本次完整产品的后续必做项，不能用起稿通过代表首部动画或 PF01/PF07/PF12/A01 全部完成。纸剪候选的验收与发布独立进行。

目标前后示例：输入“快递员发现每送出一个包裹都会失去一段记忆”。目前叙事模板始终生成四个 4 秒占位镜头；本批应先出现可编辑故事和由内容决定的场镜建议。用户删掉第二场、把某镜建议时长改为 6 秒，确认后只建立余下场镜。画面状态显示“待制作”，无素材时没有假缩略图，不把拟写对白显示为已配音，也没有可播放成片。

## 2. 事实基线与已有能力

审阅基线为材料正式 canonical `evidence/project-start-20261003/release-result.json`，SHA `2610bbd4afb6bc2b5fbbed475430a3e3996874e1bfb8ebb7bee3244adf10a1c0`。其 BE623 位于 `.local/backend-build-project-recipe-candidate-v1`，FE1002 位于 `.local/frontend-build-material-start-candidate-v3`。后续实际实现必须从 Root 当时选定的最新正式基线派生；本草案不覆盖纸剪在途变更，不指定未来迁移编号。

以下路径以相应固定源码根为前缀。

| 用户概念 | 确切已有表示与入口 | 本批使用方式 |
|---|---|---|
| 故事/梗概 | `entity` 的 `type='script'`，`internal/domain/script.go` 的 `ScriptDocument`，`script_documents` / `script_revisions` | 使用同一剧本正文投影与不可变修订；当前不存在独立的 `Story` 表，不另造故事真源 |
| 场次 | `ScriptDocument.scenes: ScriptScene[]`；场次标题为 `kind='scene'` 的 `ScriptBlock`，相互用稳定 ID 关联 | 场号仅展示，重排不能改场次身份；地点只绑定已有且可读 `location` 对象，本批不自动生成地点/人物 |
| 叙事内容 | `ScriptBlock` 的 `raw/action/character/dialogue/parenthetical/transition` 等既有类型 | 梗概用 `raw` 块、场次行为用 `action`；不要向现有验证器塞未支持的 `synopsis` 块类型 |
| 镜头 | 普通 `entity.type='shot'`，`title/content/properties.durationSeconds` 与 `boardItem` | 只建立用户选定镜头；计划时长是建议，未测得声音时长，未形成时间线使用 |
| 来源与覆盖 | `ScriptRequirement`、`ScriptAnchor`、`ScriptProposal`、`ScriptLink` | 镜头来源锚到已确认正文块；Unicode scalar 偏移与 quote/SHA 由服务端编译，禁止模型自行猜偏移或“确认覆盖” |
| 剧本编辑 | `studio/src/ScriptStudio.tsx`、`ScriptFileIO.tsx`，`script.initialize` / `script.save` | 首次落地后用原编辑器；修改已结构化稿不能走 `entity.update.content` 绕过投影守卫 |
| 镜头建议 | `script.shots.propose` / `script.shots.apply`，`internal/data/script.go:369–435` | 复用同样的验证、来源与投影规则；当前单条命令不构成整份故事的原子批次 |
| 覆盖判断 | `coverage.requirement.upsert` / `coverage.link.upsert` / `coverage.confirm` | 起稿只建立要求和关联；需要人看过真实 Take 后才能 `coverage.confirm` |
| 媒体继续制作 | `MediaProductionDialog.tsx`、`ReferenceProductionDialog.tsx`、`TakeCompare.tsx`、`Workbench.tsx`，原 `take.select` / `clip.upsert` / `timeline.edit` | 新镜头定位到同一对象；本批不自动生成、不自动采用、不自动插入占位媒体 |

已有命令统一经 `POST /api/v1/projects/{projectId}/commands`。现有脚本查询为 `GET /api/v1/projects/{projectId}/scripts/{scriptId}/revisions/{revision}?branchId=...`；现有 `scripts/commands/{commandId}` 仅返回保存的 result，不能冒称它已经提供本草案要求的完整语义 accepted/rejected 回执。

## 3. 新入口与项目身份

在“开始创作”提供“一句话写故事”。已有叙事模板和旧项目保持原样；禁止自动清理旧四镜占位，禁止在升级时迁移旧正文。

为使首批范围可落地，新入口通过既有幂等 `project.create` 创建 `kind='blank'` 的最小项目容器，名称存入原创建 request.name，用户原话存入 request.description 与初始 Brief.goal（现有 `internal/data/store.go:396`）。它不调用 `initializeTemplate('narrative')`，所以不会生成旧四镜壳。产品页显示“叙事起稿”这一工作任务，不要求用户理解内部起始模板种类。项目 kind 当前决定初始化模板，不应伪装成已形成叙事内容。以后如需新增专门起始配方，需新的版本化入口；不得改变既有 `project.create` 相同输入的回放含义。

输入草稿先按 workspace/actor 保存在已有 `useLocalDraftJournal` 模式内；项目创建确认后，映射为 workspace/actor/project/branch 下的起稿草稿。同一创建请求丢回执时仅查询原 operation，未确定前不新建另一项目。关闭窗口前后保留原话、项目 ID 和创建身份。

已有项目只允许在当前分支新建一份独立剧本，不替换现有剧本或同名镜头。用户选已有稿改写时进入现有文字修订流程；首批不把“新增故事”和“改写整部旧片”混在一条命令中。

## 4. 可复用 Harness 与必要新增

可复用的是 `internal/harness` 中已有 Run/Session/PlanRevision、Temporal activity/outbox、Attempt、冻结 Scope、预算、provider unknown、取消与授权检查，以及 H1 的本机持久请求、完整 admission、proposal/bind/apply/handoff 分离模式。

具体参照 `text_revision_types.go`、`text_revision_repository.go`、`text_revision_admission.go`、`text_revision_tools.go`、`text_revision_projection.go`、`text_revision_handoff.go`；前端参照 `HarnessTextCreationFlow.tsx`、`harnessTextRunModel.ts`、`harnessTextProposalClient.ts`、`harnessTextRunSubmission.test.ts` 与 `textRevisionQueue.ts`。

H1 当前只接收 1–50 个已有文字目标及 before SHA；`text.revision.preview` 只生成这些目标的修改，不能创建场次/镜头。不能先捏造空镜头供 H1 修改，也不能修改其工具语义来扩大旧冻结 Run 权限。

本批拟新增工具 `story.outline.preview@1`，effectClass=`proposal`，只提交结构化建议，不执行业务命令。HTTP/工具标识均为本合同拟议，当前系统尚不存在：

| 操作 | 拟议入口 | 结果与作用 |
|---|---|---|
| 发起 | `POST /api/v1/runtime/projects/{projectId}/story-outline-runs` | 原子持久原请求后经原 outbox 启动一个 text Run；固定 runId/sessionId/branch/原话/已有 Brief revision 与预算 |
| 创建回执 | `GET /api/v1/runtime/projects/{projectId}/story-outline-run-admissions/{runId}?branchId=...` | 完整原语义 accepted/rejected；普通 404 不证明未发 |
| 查看建议 | `GET /api/v1/runtime/runs/{runId}/story-outline-proposals[/{proposalId}]` | 返回不可变原模型建议及实际输出合同检查结果；沿用 Run 当前读取权限 |
| 编译应用预览 | `POST /api/v1/projects/{projectId}/scripts/outline-preview` | 接收选定 proposal 的引用和人编辑后的完整草稿，只读编译精确对象变更；无模型、无业务写入 |
| 明确应用 | 原项目 commands，`type='script.outline.apply'` | 一笔既有 CommandLog 事务落地选定故事/场镜；完整语义回执 |
| 核对应用/撤销 | `GET /api/v1/projects/{projectId}/scripts/outline-commands/{commandId}?branchId=...` | 原 actor/项目/分支/完整命令核对；先复用已验证内容/纸剪回执模式，不用旧 result-only 查询凑数 |
| 撤销预览/应用 | `POST .../scripts/outline-undo-preview` 与 `script.outline.undo` | 原组新增对象无后续改动/引用时整组撤销；否则定位冲突，不能通用 delete 或 generic undo |

模型计划与提案采用持久类型化候选记录，引用原 Run/Attempt/tool invocation；这是待人审阅的候选，不是另一套运行状态或命令结果真源。具体表设计由实现时检查现有 migration 再定；不强行将新对象结构塞进 `harness_text_revision_proposals` 的文字专用 schema。

## 5. 冻结输入、建议与人编辑稿

首批限制一份短故事、1–12 个场次、1–36 个镜头；超过范围明确保留草稿并提示缩小本次，不静默截断。原话支持 1–8000 UTF-8 字节；结构化建议整体上限 128 KiB。限制要在 UI、schema、服务端一致，不能靠只限制 textarea 字符数。

冻结输入至少为 `{runId,sessionId,branchId,idea,briefRevision,briefDigest,readReferences,budget}`；服务端从权限范围解析引用，不接受浏览器提交的伪造当前项目快照。首批 `readReferences=[]`，只有用户原话和当前可读 Brief 事实，不自动发送素材/全项目聊天。用户事实、模型创作假设分列，原话永久可回看。

工具输出至少为 `{proposalId,inputDigest,title,synopsis,scenes,shots,assumptions}`。场次和镜头使用提案内稳定 localKey；镜头需引用有效场次和正文 localKey，含标题、意图/画面描述、用户可调的建议时长。首批场镜顺序均为显式数组；模型不得分配数据库主键、命令 ID、Take ID、媒体 URL、已批准状态或完成比例。

服务端对完整模型结果校验 schema、引用、数量、文字长度、有限数值及建议时长。无有效 scene/shot 或结构错误时原文和诊断可查看，但无“确认写入”；不自动追加付费纠错。一个明确生成动作只准入一个原 Run，不以解析失败新建第二 Run。

用户可改梗概/场次内容、删选镜头、调整顺序与计划时长。编辑生成自己的 draftRevision/draftDigest，原模型 proposal 不改写。取消某场自动显示其关联镜头将被排除，需在应用预览完整列出；“保留一镜但删除其来源场次”属于阻塞错误。不能把改过的人稿回写为“模型原输出”。

## 6. 应用预览与原子写入

预览返回 `{plan,commandScope,expectedRevisions}`。plan 固定完整 actor/workspace/project/branch、当前项目与分支/board revision、原 proposal 和 input digest、人稿 digest、编译器版本、所有输出 ID、正文结构、来源锚、board 布局、将创建/更新的精确字段以及变化清单。

输出 ID 从一次稳定 commandId 与 localKey 派生，或在首次预览前持久分配；重试不重新分配。改变人稿需重新预览，重新审阅；旧待确认提交不能用新人稿替换原内容。草稿相同的只读核对不会生成新的业务提交。

`script.outline.apply` 服务端重编译并比对全部计划，重新检查 edit 权限、archived 状态、expectedRevisions 与既有队列/租约入口，使用原 transaction helper 原子形成：

1. 一个 script entity、一个 ScriptDocument 及其 revision，实体 content 严格等于 `ScriptText(document)`。
2. 用户选定的 ScriptScene 和 ScriptBlock，来源锚与 ScriptRequirement。
3. 选定镜头的 ScriptProposal、shot entity、boardItem 与 ScriptLink，proposal 状态与该条原 commandId 一致。
4. 实际 CommandLog changes/result 与原语义 accepted 回执。

任一步失败整组回滚；无部分镜头落地、无多条前端顺序 POST 假装一笔原子确认。复用 `initializeScript/saveScriptRow/scriptRefs/guardScriptProjection/captureScriptRevisions` 等规则并做最小内部重构，不能从 HTTP 绕过命令事务直接写表。现有单条 `script.shots.*` 行为保持兼容。

本批不写 Asset、TakeSelection、Clip、Caption，不创建假媒体，不把计划秒数计为实测时长。确认页可明确勾选场/镜，按钮文字含“建立 N 场 / M 镜头”；确认后焦点到新剧本或第一镜，并列出后续“制作素材 / 比较候选 / 去时间线”。

## 7. 未知状态、取消与重开

| 边界 | 要求 |
|---|---|
| 本机持久化失败 | 未发送任何有副作用请求；保留页面输入，显示“尚未提交”，不能转成业务 unknown |
| 创建 Run 丢回应 | 保留完整原 request/identity；只 GET admission。显式续作先 GET，只有完整可判定 not-found 才可沿原 ID、原预算与原输入重发 |
| provider 已发送未知 | 读取原 Run/Attempt；没有查询能力时保留 unknown 与实际说明，不自动生成第二次，不假定零费用 |
| 提案已存在 | reload/关闭浏览器重开以原 Run/Proposal ID 查回；不能仅靠内存或原页面对象保存 |
| 取消生成 | 沿原 Run 控制面请求取消，说明已派发外部请求可能继续；已生成建议可留存，已确认业务命令不因此撤销 |
| 应用丢回应 | 用完整语义原 commandId 只 GET；普通 400/404/409/5xx 不充当永久拒绝，耐久拒绝须完整命令和原原因一致 |
| accepted 后本机保存、队列清理或 refresh 失败 | 仍显示已写入，并标明本机清理/页面读取待完成；不可降为 unknown、不可新增应用 |
| 相同 ID 本机两份记录不一致 | 只允许 prepared/uncertain 的本地状态差异；其它语义不一致均保留原 pending、禁自动合并 terminal、提供原身份 GET 核对 |
| 权限/工作区/分支变化 | 旧异步回调不能展示在新 scope；viewer 可按当前读取权限核对原提交，不能启动/续发/应用；读取也失权时不泄露旧正文 |
| 当前项目变化 | 原建议可回顾，原计划不能静默换基线；保留人稿，明确重新预览并确认差异；已接受结果仍是真实历史 |
| 再次生成 | 明确用户动作分配新 Run，旧候选与人稿保留；全项目刷新、重新打开页面、选择别的镜头均不触发生成 |
| 应用后再打开 | 以实际 CommandLog/ScriptDocument/revisions 定位；后续已编辑内容不能被旧起稿 UI 覆盖。原 Run 只显示原建议与其应用结果 |

本机 key 至少含 workspace/actor/project/branch，以及草稿/Run 身份。多标签页共享同一 pending 事实并用既有序列化队列约束；不得另造自动重播命令队列。离线允许编辑人稿，联网后须重新预览，离线不执行生成或应用。

## 8. 模型配置与真实验收路径

继续复用用户已经授权的供应商配置来源 `C:\Users\qianye\projects\SY\SY\backend\.env`。本次合同撰写未读取其内容、未调用供应商。已有 `scripts/import-provider-config.mjs` 明确将 SY 的 `SUYUAN_MODEL_*` 映射到忽略管理的 `backend/.env` / `deploy/.env`，不回显值；已配置环境不重复导入。

实际 text gateway 代码为 BE623 `internal/gateway/gateway.go:125–140`，环境字段 `ORAFO_TEXT_ENDPOINT` / `ORAFO_TEXT_MODEL` / `ORAFO_TEXT_API_KEY` / `ORAFO_TEXT_TOKEN_PARAMETER`；`cmd/api/runtime.go:31` 与 worker 使用同一 Gateway/Temporal wiring。`scripts/run-native-binary.mjs:9` 读取 `backend/.env`；`deploy/compose.yaml:70–77` 引用部署环境。配置身份记录模型与不含秘密的 configuration digest，不把凭据/带密钥 URL 写入提案或证据。

前端先读 `GET /api/v1/runtime/capabilities` 的 `text.generate.available` 和 `durableExecutionAvailable`，复用 Runtime.tsx“模型与服务”修复入口。当前 H1 真实 MiniMax-M3 受限文字样例通过不代表新叙事 schema 或故事质量已通过；新能力需单独实际供应商样例，不能只凭 capabilities 宣称可用效果。

## 9. Root 生图设计与评审输入

Root 负责设计生成与逐页逐控件评审。首批至少覆盖以下真实状态，设计图中的示例需标为示例：

1. 一句话起稿：原话、可选标题、服务状态、保存/生成主动作。缺服务仍可手写并保留本机稿；尚无有效提案时不能假装完成模型起稿或调用本批应用命令，普通手写剧本仍使用既有入口。
2. 故事与场镜建议：原话/梗概、场次、镜头三者有清楚对应关系；默认突出内容，技术 ID 收入详情；镜头无需统一数量与时长。
3. 确认写入：梗概差异、选定 N 场/M 镜、时长“建议”标识、排除项、返回修改和一个确认动作。
4. 两类未知：模型 Run 待核对与业务应用待核对分开；只读核对和显式续作分开。
5. 已确认/重开：可定位新剧本和具体镜头，显示实际未制作项，不显示虚构成片；原模型建议与当前已编辑作品分开。

桌面 1280 与手机 390 均验收；关键按钮可达、长故事滚动、输入错误定位与焦点、双列压缩后的来源定位需要真实实现检查。图像评审不替代组件/浏览器与业务校验。

## 10. 验收清单与需求登记草案

| 编号 | 必须实际证明 |
|---|---|
| NS1 | 相同原话可产生内容对应的不同数量场镜；确认前零 ScriptDocument/shot/Clip/Take 写入；确认后精确选定数量，非固定4×4秒 |
| NS2 | 手改一场、删一镜、调整时长再预览，入库与 UI 完全一致；Unicode/emoji/真实换行来源锚正确 |
| NS3 | 结构错误、悬空场次引用、超量、非有限时长、已有对象越权引用均拒绝；只保留候选/人稿，无部分业务写入 |
| NS4 | 项目创建、Run 创建、应用各自丢响应；GET 恢复不 POST，明确续作同 ID；双标签页无第二项目/Run/镜头组 |
| NS5 | accepted 后本地写失败仍已确认；同 ID 异语义本机记录拒绝合并；viewer可读旧回执但新写失败；scope切换晚回调无泄漏 |
| NS6 | 真正关闭浏览器进程后重开同一项目/草稿/Run；升级后旧请求身份仍可核对，不能用 reload 替代关闭进程 |
| NS7 | 应用事务故障整组回滚；重放只一份 ScriptDocument 和每个镜头一份；新镜头编辑/引用后旧整组撤销冲突，不删除后续工作 |
| NS8 | 独立 PG18 匹配正式版本；mock 流程、实际供应商故事样例与真实 UI 各自记录；原始失败保留，不以 mock 宣称模型创意质量 |
| NS9 | 一个新镜头可从确认结果进入既有制作/候选/时间线现场，返回起稿不丢原建议；这只证明入口衔接，后续真实媒体/成片另验 |

已核对当前 inventory，直接关联 PF01.2（四种开始方式）、PF07.1（结构化写作）、PF07.3（镜头覆盖）、A01（Agent 实际编辑）与用户深设计 J1。P02（一句话短片）与 UTD01（任务配方、真实默认内容）是保留完整目标的上层关联；本批不能将其登记为完成。PF12.1（完整镜头意图）与 AI04（子代理分派/收集）不是本批完成项；只保存镜头描述和建议时长不能代表它们通过。本批浏览器重开也不能代替 PX01 的商品图后续配置模型验收。逐项范围与当前状态见同目录 `requirements-draft.json`。只登记本批已实际实现和验收的子范围，相关父项与完整首次叙事旅程保持未完成。当前正式 registry/三 docs/canonical 不修改。

## 11. 建议实施分工

后端先实现版本化输出 schema、确定性编译和完整语义预览/回执，在独立 PG18 证明原子性、拒绝、回放与撤销保护；随后接入既有 Harness 的 admission、tool result 与 outbox。不能先在 UI 批量调用单条写命令，再补整体恢复。

前端先用固定合同样例实现原话输入、故事/场镜编辑、预览与两类未知恢复，逐页生图和评审通过后落地控件。绑定后端固定合同后，验证单次应用与重新打开；最后才做有界真实供应商与真实浏览器端到端，保存原始输出与人修改后的实际对象对照。

实现交付应附准确新增文件/迁移和边界测试，保留现有 H1 与纸剪原合同回归。本草案只给行为与复用点，不虚构未来数据库迁移序号、生成成功率、时延或成本。
