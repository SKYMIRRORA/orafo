# G02 故事短片方法包：差距审计与合同草案 v1

**状态：Root 已批准独立 domainExecution adapter 方向；本份细化合同待整体验收准入。只有只读代码审计与拟议合同；未写产品、未生成新图、未运行服务或供应商。**

## 1. 结论与依据

应新增真实的 **story-short 领域方法适配器**，复用现有 Story、Film、Production 与交付事务。不能把六个页面链接包装成方法，也不能把结构化故事塞进 G01 的普通文字/图片阶段。

原文第 13.3 节要求实际方法文件、输入输出 schema、依赖、模板、示例、固定安装版本与真实调用；13.4 的故事短片行要求“结构/时长分配、角色/场景定向、试样、覆盖分镜、声音与剪辑”，输出“剧本、设定、镜头和成片”，检查遗漏剧情、角色引用、时长与声音。K01 要求模板、能力、工作流和输出贯通。深设计 §4.3–4.6 / AI09 要求原作品入口和仅重做指定项。[R01–R04]

基线为 FEv14 1369 文件、BE740 整合候选（尚未构建验收）。BE740 仅作固定源码审计点，不冒称其已部署。Root 正在修复 G01 实际 provider 返回后 `ARTIFACT_REFS_REQUIRED`；该故障仍未闭合，G02 不引用两阶段示例为真实供应商已通过证明。逐文件 SHA、行号和原句见同目录 `source-evidence-v1.json`。

## 2. 已有能力与真实缺口

| 区域 | 已有实现，可复用 | G02 仍缺 |
|---|---|---|
| 方法安装与执行 | 项目 install/add/enable、不可变依赖 lock；G01 完整原串准入、逐阶段输入回执、人工确认、同 Run 暂停恢复、失败阶段 redo | 故事方法包、领域输入 resolver、领域阶段/结果 union、方法与原 Story/Film/Command/导出关联 [S01–S03] |
| 故事起稿 | 原话+固定 Brief → 专门 Run → server typed proposal → 人工改稿/排序/删选 → 只读编译 → script.outline.apply/undo；1–12 场、1–36 镜 | 把该完整链纳入固定方法；从已存剧本接入；角色/场景定向表；方法级结构修订影响计划 [S04–S07] |
| 领域来源与单项生成 | FilmSource 固定 script revision/origin command/shot/usage；5 类原 Run；明确角色与首帧 binding；reference / Take / Clip 独立变更 | 各项属于哪个方法版本、阶段、条目/代次、原授权预算；已接受依据的级联检查，不是默认“最新候选” [S08–S10] |
| 分镜覆盖与局部替换 | orderedShots、ScriptRequirement/Link、coverage-confirm 固定 Take；usage-replace 只改 U1，undo 保留 U2 | 方法结果中的遗漏剧情表、目标覆盖集合与人工判断、仅重做一镜后下游影响清单 [S10–S12] |
| 声音与字幕 | SpeechDocument/稳定 segment/VoiceVersion/送读确认；逐句生成采用与本地拼接；原 ASR + 人工文字时间校正/拆合；字幕源映射 | 每句/整段在方法中的原件绑定和“必需输出已齐”检查；旧字幕/仅有无关字幕不得算完成 [S09,S13] |
| 预演与交付 | V2–V5 按真实特征取最低版本；fixed digest；实际导出；固定 video/SRT/source/cover 和审核、seal；可回源编辑 | 方法结果包跨文档与媒体类型的检查器；修改后旧结果保持历史、当前包明确过期；方法运行验收 [S14–S16] |

已有证据须分层：Story 有正式 release 的有限起稿/采用/撤销证明；Film 有真实 20 秒有声字幕成片及源工程导入/再编辑证明。这证明原能力可用，不证明故事 **Skill** 已运行，也不证明所有场数、题材或所有专业能力已验收。[E01–E03]

## 3. 不能直接套 G01 v1 的具体原因

1. `validateMethodExecution` 仅接受 text/enum/number-with-unit/boolean 输入，provider.text/provider.image，零 audio/video，每阶段一个目标和一个 Asset 结果。不能表达 Brief、ScriptDocument、ReferenceBinding、SpeechDocument、Clip 或固定交付。[S01]
2. 原 Story/Film Run 都校验 `Method == nil`、`SkillRef == ""`，并绑定原专用 selection。直接给 Run 填 skillRef 会破坏原校验；把其改成普通 provider Run 又丢失 source digest、proposal 和领域守卫。[S04,S08]
3. 原 ProductionSpec 最多 16 个 task；故事支持至多 36 镜，还可有更多声音句段。不能把每个镜头/句子扁平塞入 16 task，也不能削成“四镜方法”。[S02,S06]
4. G01 的“接受”只把 Asset 加入结果包；故事采用必须真正执行原 script/film 事务。不能以阶段 accepted 代替 script.outline.apply、take.select、coverage-confirm、speech.adopt 或 delivery.review。[S03,S07,S11]
5. 当前 StoryOutline 只读 Brief 文本，readReferences 为空；proposal 不可自行绑定旧角色/场景。可选视觉参考应先声明用途并绑定真实来源，不能宣称现有故事模型已理解参考图。[S04,S06]

## 4. 最小完整用户路径

两条入口共用一个固定方法版本、一个 Invocation 和原领域原件。

- **从故事开始**：固定 Brief 与用户原话 → 人工核对结构/场次/镜头/时长 → 确认写入原 script/shot → 明确角色/场景方向和试样 → 覆盖其余镜头 → 逐句声音/剪辑/字幕 → 审看实际成片 → 固定结果包。
- **从已存剧本继续**：选择当前同分支 ScriptDocument 与合法来源 → 只读核对原稿、镜头和已有使用 → 显式纳入已有原件（标为本次复用，不伪称本次生成）→ 进入第一个尚未满足的领域阶段。

默认样例可为四镜、约 20 秒；方法必须保留 1–36 镜，四镜不是隐藏上限。现有手工剧本也是必需接入路径。当前 Film 要求的合法 originOutlineCommandId 无法表示它，必须增加受审阅的既有剧本 resolver/source union；依赖未完成期间只能明确“此来源待接入”，不得伪造 outline command，也不得把只支持 outline 原稿记成 G02 完成。已生成的媒体始终先是候选，Stage 确认、采用和时间线使用是三件事。

## 5. 拟议方法包（尚未安装、不可执行）

```text
skills/story-short/
  SKILL.md
  skill.yaml
  schemas/input-v1.json
  schemas/output-v1.json
  schemas/stage-action-v1.json
  prompts/structure-v1.md
  prompts/visual-direction-v1.md
  prompts/shot-v1.md
  prompts/voice-cues-v1.md
  templates/direction-sheet-v1.json
  templates/coverage-checklist-v1.json
  templates/result-package-v1.json
  references/production-rules.md
  assets/README.md
  tests/{positive,negative,recovery,redo,existing-script}/
```

建议新 ID `orafo.story-short@0.1.0`，先标实验状态。包内引用资源必须清单化并保存 SHA，不含某个验收项目 ID、客户内容、音色凭据、固定服务地址或真实供应商输出。正文和资源按阶段需要加载；不修改任何已发布 builtin hash。安装/启用/实际执行仍分开。

拟议执行契约为新的、与旧字段互斥的 `domainExecution: {schemaVersion:1, kind:"story-short", adapterVersion:"story-short-v1", stages, outputs}`。**不改变旧 `execution.schemaVersion=1` 的含义**；新字段省略时旧序列化/hash/行为不变。最终类型与字段名由实施时统一 OpenAPI 固定，不在本草案冒充现有 API。

### 输入契约

- 项目/分支、固定 SkillInstall/依赖 lock、当前 Brief ID/revision/digest。
- start 闭合联合：`idea {text}` 或 `existing-script {scriptId,revision,originProof}`，不可同时填写。
- 作者明确选择的目标时长、最大镜数（1–36）、语言、画幅与交付规格；预算单列，不把期望时长当实际媒体时长。
- 可选参考为同分支的真实固定 Take/Asset/Binding/version/hash，用途限定 identity、visual-style、environment 或 firstFrame，并区分阶段。v1 只将视觉参考送往已支持该角色的 Film 制作；不默默塞入原 StoryOutline。
- 角色/场景方向是 typed 人工表：对应 script block/scene IDs、实体 ID/revision 或“需创建”、明确文字来源、可选已确认 EntityDetails/参考版本。人物不存在不能自动杜撰身份。
- 声音方案为显式 narration/dialogue/silent，旁白或对白绑定可编辑逐句文稿与固定声线；不能用生成音频时长代替原文/句段。
- 拟议总预算覆盖 text/image/video/audio 和 redo；每次领域动作只分配本次已明确授权的子预算。安装/预览/技术检查不计模型生成，原外部 attempt 预留与结算不能双计。

### 最小阶段和完成条件

| 阶段 | 复用动作 | 接收凭据与实际结果 |
|---|---|---|
| 1 结构与时长 | 原 outline Run/proposal、StoryStartEditor、apply；或固定已存 script | 完整原 command receipt + ScriptDocument revision、scene/block/shot/link IDs；假设可见；作者确认镜头顺序与目标时长 |
| 2 角色与场景方向 | 原 auxiliary/EntityDetails、direction-image、固定参考/明确采用 | 方向表与真实 Entity/Take/Asset/Binding pin；角色/场景关联完整；没有角色的故事明确为空，不假造人物设定 |
| 3 首个试样 | 选一个真实 shot 的 shot-image → 已确认首帧 → shot-video（所选路线需要时） | 实际可解码图/视频及固定首帧；作者审看构图、角色与动作；未审看不批量推进 |
| 4 覆盖镜头 | 按 Data orderedShots 展开条目；原单项 Run、take-select、coverage-confirm | 每个必需 requirement 对应明确 link + Take + 人工 reason；仅生成画面不等于叙事覆盖通过 |
| 5 声音、剪辑与字幕 | 逐句编辑/送读/试听采用、拼接；原 usage；ASR/校正/字幕应用；预演 | SpeechDocument、segment/Voice/Take、固定 usage 与实际源区间、transcript/caption anchors；实际节目可播放且时长/字幕与声音核对 |
| 6 固定结果包 | 原 checked RenderPlan→export；原 DeliveryStudio bind/review/freeze/seal | 剧本/方向/镜头/声稿/时间线固定引用 + 成片实际 bytes + brief要求的字幕、封面、源工程与审核/交付 ID；缺任何必需项只能 partial |

以上六阶段是方法组织，不要求用户重复批准原本已确认的相同动作。作者在原领域编辑器已经完成的确认可凭真实回执绑定，方法不能再要求点一次无意义的“批准”。主观检查只记录真实作者判断；技术检查通过不能冒称人物一致/剧情完整/节奏满意。

## 6. 唯一调度与领域适配边界

保留一个 Production workflow / reconciliation 安全边界，不新增 Story 专属 scheduler、内存队列或前端自动逐 POST 执行器。

新增 opt-in domain adapter 注册表，只允许上述既有领域操作；不允许任意 HTTP、tool 名或 JSON command 字符串。适配器负责固定源、创建/关联原 Run、核验领域回执、投影阶段状态。实际 provider 请求仍由原 Story/Film Creative workflow 与 Attempt 执行；媒体导出/ASR仍由各自已实现的原任务机制执行。

六个阶段作为有界 StageGroup；镜头/句段是持久、具独立代次的 StageItem。itemKey 使用原 shot/entity ID 或 document+segment ID，不能使用数组序号。组内展开量由 manifest 上限及当前批准预算约束，不能把 36 镜切成三个互不相识的 Invocation。该分组/展开是 Production opt-in 扩展，旧 16-task 计划保持原规则。

父动作与子操作使用同一稳定身份预留，并与原领域提交在共享事务/既有 outbox 中关联。优先抽取现有仓储的 transaction helper，不能先向自己发 HTTP、失败后另建第二子 Run。若跨原件提交已成功而回包丢失，方法只读原 receipt 重建关联；无完整 proof 不把条目标成已完成。

**一份事实一位所有者**：方法只保存原件 pin/操作关系及人审依据，不复制 ScriptDocument、Take.selected、Clip、字幕或导出状态为第二权威。当前投影与固定历史结果包分开。

## 7. 领域结果、确认与局部重做

新结果必须是闭合联合，不强迫所有结果变为 Asset：script-revision、direction-set、shot-coverage-set、speech-document、timeline-revision、render-output、fixed-delivery。每个 pin 含原 scope、ID、revision/hash、生成或复用来源、原 command/admission/审核引用。实际媒体必须读 bytes 验 SHA/decode，不能只保存 ID。

- 未接受的一镜/一句：新 item generation，沿原严格 source/admission；已知失败才可显式 redo，unknown 只 GET。
- 已接受镜头要重做：保留旧选择与旧包；新 generation 先候选比较，采用与 U1 替换继续由原领域显式命令完成，U2/兄弟 item 不动。
- 改已接受剧情/镜头顺序：先用原 script.save 或专门结构修订计划列出精确影响。不能对已编辑工程再次全量 outline.apply，也不能将旧 Stage accepted 原位改写。旧结果继续可查看，新阶段选择固定到明确的新稿修订；相关 coverage/voice/caption/export 标待复核。
- 改一句文字：原 segment ID/contentRevision 与其他句不混；仅该句生成/对齐变化，拼接/字幕/最终 render 显示依赖失效。停顿变化与原文变化继续沿现有不同语义。
- 已确认上游不被迟到 Run、finish 重放、worker 重启撤销。失效只作用于“当前包是否可交付”，不抹掉旧事实。
- 不提供“整包 undo”去反向覆盖人工修改。撤销仍是原领域有 CAS/完整范围的 undo；不支持安全撤销的原件只呈历史/显式新修订。

## 8. 必须补齐的 API/数据契约（均为拟议）

1. **领域方法发现/安装**：原 MethodSourcePage / MethodInstall 增加 story-short 的完整固定依赖、分层资源清单与检查器说明。
2. **只读方法预览**：scoped `POST /runtime/projects/{p}/story-method-preview`，闭合 typed input → planDigest、源 pins、阶段/条目、预算与确切缺项；不造业务原件/Run。
3. **持久 Invocation 准入与恢复**：scoped create + admission GET + projection GET，完整四 scope/actor、原 canonical/string/hash、fixed version、accepted/rejected/typed not_found；viewer只读投影不取他人原 proof。可复用 G01 内核，使用新 DTO profile，不能给 v1 偷塞字段。
4. **领域动作回执**：稳定 messageId + Invocation/StageItem/代次 + expected revisions + 闭合 action；只允许 start-existing-domain-operation、bind-verified-result、request-local-redo、pause/resume/cancel。绑定结果不是信任浏览器，服务端同事务解析原件权限/完整原回执及 source。POST收到与实际完成明确分开，读取当前状态与恢复始终通过独立 GET原动作。
5. **原领域 receipt 覆盖缺口**：outline、film.step、fixed delivery已有专用完整回执；现有 ScriptCommandReceipt 对 script.save 等只返回 result，并无原 canonical/request；资料确认若同样缺完整 proof，也不能据最近 history 宣称完整成功。需在此 opt-in adapter 中持久原 canonical与完整effect，或补相应受限命令 receipt；不改变旧所有 generic 命令恢复策略。
6. **已存剧本来源 resolver（必需依赖）**：当前 Film 要求 originOutlineCommandId；必须新增经过审阅的 source union/resolver，覆盖手工原生剧本与有合法 outline 来源的旧稿，按真实脚本及需求/link/对象版本固定，不编造命令。手工稿尚无镜头时复用原 requirement/proposal/apply 路径，在结构阶段明确建立与人审映射；不能默默用空集合让覆盖检查通过。
7. **阶段检查与固定包**：scoped只读 check → technical检查、人审项、缺失/过期/unknown清单；显式保存固定结果 manifest。不能只沿用 Film readiness.canDeliver，尤其字幕/方向/覆盖的缺项需服务端 authoritative检查，不仅 FE checkbox。
8. **跨领域预算与并发**：父预算分配和原子子 operation 预留；同 ID、并发tab、重启、旧回包不重复收费；父 cancelled 不能吞掉已派发 unknown reservation。现有 source/permitted tools 继续每次准入重验。

具体路径和字段在 Root 准入后由统一 BE 类型/OpenAPI冻结；前端不得先写手抄 wire。新增迁移号实施时与团队协调，本设计不占号。G06/PF17仍独立集成：不默认注入 memory/decision，任何未来消费都必须在方法依赖与 typed source 中明确声明。

## 9. 前端最小接线

复用工具与方法→安装→执行入口；工作室内导航到原 StoryStartEditor、ScriptStudio、FilmStudio 与 DeliveryStudio，携带严格 Invocation/item return context。原编辑器独立使用仍可用，不能因存在方法接管其普通流程。

新 MethodStory* 组件只做阶段导航、明确输入/缺项、真实来源、人审与恢复、结果包；不复制六套编辑器。进入领域编辑器前后保存原项目/分支/方法/条目身份，未确认 journal 只恢复原操作。每个新增界面及控件仍须 imagegen→自审→Root图审后才实现；本轮无页面或图稿。

## 10. 实施归属建议与完成门禁

- **Data/domain**：typed source/result/check adapter、脚本来源分支、原命令proof桥、当前包失效检查。新 story_method_* 文件为主，旧 transcript/film command只加受限胶合。
- **Harness**：独立 domain method schema/parser/compiler、StageGroup/Item与父子准入、原Production生命周期适配、完整admission/action receipts；不另造worker。
- **FE**：schema-driven输入、阶段/结果投影与既有编辑器 return胶合；任何原子写操作复用明确 typed client/manual journal。
- **Root**：共享 compiler/Production glue三方合并、生成统一DTS、imagegen图审与真实UI/媒体/供应商验收、正式发布。

首批最低验收：全新故事（四镜只是样例）真实 provider完整方法一次；已有 outline 稿半程接入与手工原生剧本接入各一次；1镜与36镜纯编译/预算/排序；缺输入/引用越权/过期、原受理丢答GET恢复；人审停点worker重启；只重做一镜/一句且U2与其他原件exact；脚本人工修改导致精确下游待核对；最终真实MP4/SRT/源工程/封面按Brief齐全且可回源编辑。若silent路线不要求字幕，由明确Brief与方法输入决定，不悄悄删除必需输出。

上述每一项都绑定固定方法版本与Invocation。单项Film成功、目录中存在一个文件、生成一串素材或漂亮进度页都不能替代该门禁。

## 11. Root 待裁决点

Root 已批准“新 domainExecution/story-short adapter，不混 G01/Film metadata”方向。后续按独立切片实施 Production 内 StageGroup/Item、原领域编辑器/事务及必需手工稿 source union。任一依赖未完成，G02 保持部分实现；只支持已有 outline 不算整项完成。视觉参考首版只作用于明确的视觉阶段，不能冒称已参与结构创作。完整故事核心 Skill 仅在六阶段和上述真实验收齐备后标完成。

本草案不缩小用户全文范围：其他题材、角色资产包、商品视觉以及专业深度条目仍是各自工作，不借 G02 批量勾选。


## 12. 精确源码索引

以下链接指向本次固定审计源，完整 SHA 与逐行摘录见 [source-evidence-v1.json](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/design/story-method-package-20261005-v1/source-evidence-v1.json>)。同一编号可包含多个原件。

- **R01** 实际方法包与固定安装依赖：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/ORAFO-完全重构开发命令.md:1877>)
- **R02** 故事短片六类方法与核心完成范围：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/ORAFO-完全重构开发命令.md:1898>)
- **R03** K01 模板、能力、工作流和输出贯通：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/ORAFO-完全重构开发命令.md:2579>)
- **R04** 方法复用领域能力、局部重做与真实作品结果：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md:242>)
- **S01** G01 v1 输入/阶段/能力限制：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/harness/skill_invocation_compile.go:16>)
- **S02** 旧 Production 16-task 限制：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/harness/production_types.go:154>)
- **S02** 已有唯一 Production workflow 与原 Creative 子工作流：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/workflows/production.go:14>)
- **S03** G01 结果为单选 Asset proof；输入固定 task/run/generation：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/harness/skill_invocation_types.go:97>)
- **S03** G01 人工确认及未明确外部请求 guard：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/harness/skill_invocation_inputs.go:13>)
- **S04** Story Brief-only 输入与不兼容 generic Method 的原 Run 验证：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/harness/story_outline_types.go:16>)
- **S05** 原话创建和双 journal 移交：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/StoryStartHost.tsx:25>)
- **S05** 原 Story 受理、人工稿、只读计划与手动回执恢复：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/StoryStartController.tsx:39>)
- **S05** 既有人工故事编辑器：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/StoryStartEditor.tsx:11>)
- **S06** 结构化故事提案、原身份与 1–36 镜限制：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/domain/story_outline.go:34>)
- **S07** 原 outline 只读预览及完整命令回执路由：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/httpapi/story_outline.go:15>)
- **S08** 原 Film 五类专用 Run 与 Method 排他校验：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/harness/film_types.go:16>)
- **S09** 明确 script/shot/usage 来源和声音/参考实际 pin：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/domain/film_source.go:17>)
- **S09** 当前 Film 必须真实 outline origin；手工稿 resolver 尚缺：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/data/film_source.go:42>)
- **S10** Data 明确排序的镜头、声音、使用与技术 readiness：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/domain/film_context.go:88>)
- **S10** 现有 Film readiness 是有限技术检查：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/data/film_context.go:16>)
- **S11** 原严格单步 Film 操作/完整变更回执：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/domain/film_step.go:86>)
- **S11** 既有 Film source/step/read route：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/httpapi/film.go:9>)
- **S12** 原脚本编辑、覆盖确认、shot 创建与历史版本：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/data/script.go:108>)
- **S12** 真实 Script 编辑器写入与 Film 入口：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/ScriptStudio.tsx:61>)
- **S12** Film 局部使用替换与原单步预览：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/FilmStudio.tsx:96>)
- **S13** 前端真实旁白字幕反向完整性检查，不能替代新服务端方法检查：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/filmDeliveryCaptions.ts:34>)
- **S14** 真实特征选择最低适用 render；每版固定原 digest：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/filmRenderPlan.ts:15>)
- **S14** 导出保存原请求、GET 恢复与明确同 ID 重试：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/filmExportClient.ts:107>)
- **S15** 真实 fixed-delivery 路由与命令proof：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/httpapi/delivery.go:25>)
- **S15** 交付 canonicalRequest 和固定审核清单：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/data/delivery.go:20>)
- **S15** FE 固定同一 render 的实际四类交付：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/frontend-build-narrative-film-candidate-v14/studio/src/FilmDeliveryController.tsx:21>)
- **S16** legacy Script receipt 只有 result，不是完整原请求语义proof：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/data/script.go:524>)
- **S16** 新增 generic 完整proof现只覆盖 take.select/对应undo：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v1/internal/data/command_receipt.go:13>)
- **E01** 正式故事起稿发布证明，不等于完整故事 Skill：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/evidence/story-start-20261004/release-result.json:4>)
- **E02** 实际 20 秒有声字幕导出只读验证：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/evidence/narrative-first-film-20261004/root-delivery-v1/final-render/result.json:3>)
- **E03** 实际源工程重开播放、字幕编辑撤销及明确比较边界：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/evidence/narrative-first-film-20261004/root-delivery-v1/source-roundtrip-result-v1.json:22>)
- **A01** 既有 G02 差距审计，历史基线需与本次源码区分：[源码/证据](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/evidence/narrative-first-film-20261004/core-skill-memory-audit-v2.json:226>)
