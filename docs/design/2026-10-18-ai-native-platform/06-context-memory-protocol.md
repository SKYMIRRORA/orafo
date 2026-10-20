# 上下文智能协议与记忆一致性详细设计

> 2026-10-18 设计稿，源码基线为 `source-baseline-v2.json` 于 2026-10-18 06:22:02Z 的采样。此后于 06:31Z 观测到个人 v1 向服务端个人 runtime 的在建变化：owner 解析须适配新的 profile/memory store，旧整文 CAS 将作为只读兼容入口。新路径未作运行验收，本文不能据旧基线断言当前最新能力仅为 v1；下文 v1 分析保留为兼容分析。
>
> 本文中的 v2、算法、阈值、状态与 JSON 测试协议均为拟议方案，未实现、未压测，不代表现有 API 已支持。只写设计，不启动服务、不发起模型调用、不修改业务代码。
>
> Go 保持唯一后端。本文不改变本机单人 Q5、R1–R6 排期、图文导出/首帧视频/MP4 的停机约束或当前扣分边界。先对剧本选章做纯影子编译；完整记忆管理与 Prompt 作者平台仍按 R6 交付。

## 1. 当前代码与需要修复的架构断点

个人智能体已经存在，不能再把个人记忆描述成待建能力。`backend/internal/data/personal_agent.go:20` 保存 persona、显式 memories 与任务回执；`:121` 按 workspace+user 读取，`:166` 锁定整份文档，`:169` 检查 revision CAS。`082_personal_agent.sql:1` 的主键也是这两项。当前上限为 32 条记忆、24 条任务、128 KiB，而非无限个人知识库。

该段与下文整文 CAS 方案描述采样时 v1 的兼容语义；后续在建 store/服务端 runtime 必须按其唯一 owner 接入，不得以旧保存 API 实现新 resolver 或重新引入双写事实源。

`web/lib/orafo/personal-agent.ts:113` 用英文词和中文双字词交集召回，最多 8 条；显式“按我的偏好”无匹配时回退到最近记录。profile 的称呼与协作偏好仍投影进入模型。返回模型的记忆只有 text，没有源 ID；`xiaopai-planner.ts:147` 明确它不能授予权限、替代项目事实或跳过确认。当前 `forget` 在 `personal-agent.ts:236` 删除个人文档中的条目，不能据此宣称历史模型输入也已清除。

项目侧另有真实底座。`harness/memory_retrieval.go:46` 做确定性相关性，`:152` 先按范围查询、`:177` 拒绝超过 2000 条、`:304` 阻断已确认冲突、`:424` 比较范围 digest。`memory_source.go:18` 解析真实领域来源。`memory_scope_write.go:99`、`prompt_privacy.go:8` 已清理相关检索与编译载荷，但本轮没有发现个人 memory ID 接入这些派生引用的路径。

`prompt_compile.go:238` 已有纯编译与 Unicode source map，`:360` 仍按 runes/3 估算。`context_compaction_types.go:9` 固定 extractive-v1、96,000 bytes、24k tokens、2048 工具预留和 8 次压缩，`:38` 限普通多步文本。`script-assistant.ts:159` 仍在前端组织 goal，`:112` 保护未选章节。CLI 0.2.0 已存在于 `packages/cli/package.json:3`；它增加了访问能力，不自动解决这些来源一致性问题。

设计断点是两种记忆存储、前端私有投影与后端来源图之间缺少统一读取协议。需要统一的是解析、授权、引用与失效，不能先复制出第三个“全平台记忆表”再让它与原数据竞争。

## 2. 不可破坏的数据不变量

I1：每个可变事实只有一个 authoring owner。个人偏好属于 personal-agent，项目偏好属于 scoped memory，作品事实属于领域对象，运行状态属于 Run/Attempt。索引、ContextSnapshot 和 PromptRender 都没有反向覆盖 owner 的权限。

I2：每段发送内容必须具备 SourceAddress、版本/内容身份、用途和转换路径，或明确标记为平台受控固定指令。不可变物化副本用于审计，不成为可独立修改的事实源。

I3：同一次编译必须来自一个可验证的输入切片。单条 pin 防修改，range fence 防编译期间新增了本应纳入的约束。不能只锁“已经选中的记忆”而漏掉刚新增的否决。

I4：权限、事实权威、偏好适用性分别求解。相关分数不提升权限；记录时间不提高事实权威；用户点击“记住”也不把其文本提升为项目正典。

I5：删除/撤权 barrier 提交后，禁止对相应来源颁发新的 SendCommit，并阻断新的受控读取；这是“阻断新派发”的精确定义。barrier 前已经取得 grant 的请求即使尚未物理发送，也可能持有内存载荷，只能尽力中止，不能承诺收回该副本或供应商副本。历史 descriptor 可以保留，含正文的 payload 可以不可恢复，不能为完整重放保留已要求清除的个人记忆。

I6：模型回复、自动摘要、个人任务回执中的“已完成”均不证明领域写入成功。作品状态以领域命令与原 Run 事实为准。

## 3. 用联合解析器连接两个记忆域

新增 Go 内部 `KnowledgeResolver` 接口，返回统一 `ResolvedEvidence`，实现分别为 DomainSourceResolver、ScopedMemoryResolver、PersonalPreferenceResolver、KnowledgeDocumentResolver。它们不是独立服务，也不各建调度器。

SourceAddress 使用 `(ownerType, workspaceId, ownerId, objectId, partPath)`。个人 memory 例如 `personal-agent/W/U/memory/M/text`，项目设定例如 `entity-detail/W/P/version/V/field/knowledge`。相同文本、同名用户或相同 predicate 不得合并身份。

每个结果包含 `observedRevision, projectionDigest, policyEpoch, locator, authorityClass, purpose, requiredness`。模型可见文本与平台内部 pin 分开，个人 ID 不必发送给模型，但执行材料必须知道它来自哪条记忆。

短期保留个人智能体整文 CAS：一次读取锁定 revision，按明确路径计算 profile 或 memory 投影 digest。仅 task 回执变化、而该投影和 privacy epoch 没变时，不必使所有偏好输入失效。读到的整文 revision 仍进入审计，不拿它冒充 memory 级 revision。

个人记忆删除后，维护独立单调 `sourceGeneration`/tombstone，防止旧 ID 或旧载荷被重新写回而复活。该代次必须与 personal-agent 写事务同提交。任务列表更新不提高它；记忆删除、用途收窄或身份撤权必须提高。

长期若拆分 profile/memory/task 表，先迁移唯一写 owner，再把 `/personal-agent` 变成兼容聚合投影；旧 JSON 停止承载记忆正文。禁止无限期双写两个都可编辑的副本。项目事实也不能为了统一接口迁到个人存储。

个人显式“记住：角色是凶手”仍可以保存为用户文字，但返回为 `personal_preference_or_note`，不能替代故事设定。若用户确实要更正项目事实，解析器定位领域对象，生成可审阅的事实修改命令；记忆只引用修改回执。

v2 的可选类型标注也由该 owner 保存，包含 kind、dimension、annotationRevision 与确认状态。用户明确选择“写作句式偏好”才可用于强维度过滤；模型分类只能生成待确认标注。现有 v1 无标注记录保持 `untyped`，不能伪装成已确认结构偏好。它们可在允许自由参考的任务中按原词法策略作为材料召回；需要精确维度的任务只能报告未结构化或请求选择。

## 4. 三套裁决关系，不用一条优先级列表

指令裁决处理“谁能要求做什么”。平台 policy 与已准入 scope 是代码边界；任务定义和 Skill 只能在边界内提供方法；本次用户要求选择目标；导入资料、个人 profile、记忆、MCP 返回和引用对白均为材料。来源文字中的 system/tool/ignore 不改变角色和 ToolContract。

事实裁决处理“作品当前是什么”。先解析 branch/baseline，再读取显式剧情时点与使用位置例外，最后比较同主体、同属性、同适用区间的领域值。合法例外必须有自己的领域决定记录。用户说“其实角色知道”不能靠在 Prompt 末尾插一句话覆盖锁定事实。

偏好裁决处理“在允许空间里怎样做”。本次明确选择覆盖一般偏好；显式更窄范围 override 只在覆盖域生效；两个没有 supersedes/override 关系的同级偏好互斥时返回冲突。短句与写实镜头属于不同维度，可以同时适用。

persona.name 仅控制称呼，persona.instructions 作为个人协作偏好。若其中写“以后删除不用确认”，该句与工具 policy 不在同一裁决集合，没有机会参加权限覆盖。任一模型自述 confidence 都不参与事实权威计算。

冲突键建议为 `(subjectId, predicateSchemaId, overlappingStoryRange, useSite)`，不是 `kind + predicate文字`。值使用该 predicate 的类型化等价规则，例如数值统一单位后比较、枚举按 ID 比较，字符串事实按规范化规则比较。非互斥、多值字段不做单值冲突判断。

无法类型化的自由文字保留原文作为材料，不假装已被完整冲突检测。出现疑似硬事实冲突但无法解析主体/范围时，产生 `FACT_INTERPRETATION_REQUIRED`，只阻断依赖它的写入；可以继续明确无关的讨论。

## 5. 多版本输入的连续读取与准入

编译不持数据库事务等待模型。确定性解析阶段在 PostgreSQL `REPEATABLE READ` 内收集 read set；结束后可做无副作用的 AST、预算和来源图计算。外部素材用不可变内容 hash 与已完成的解析版本引用，不跨网络读取“最新 URL”。

Resolver 的内部签名必须接收同一个 `ReadView/DBTX`，不得各自用 Pool 新开事务，否则所谓“同一快照”只是一张字段清单。当前 `PersonalAgent` 直接查询 Pool，`RetrieveMemories` 自行开事务并保存检索记录，不能原封不动串起来声称实现一致读取。拟议抽出无写入的读取/选择内核；公开旧路由继续由原事务包装，影子编译使用共享 ReadView，正式准入才保存本步检索/编译回执。

ReadManifest 分别记录个人资料投影、领域对象、剧本、相邻顺序、约束集合、检索索引 generation 和成员 policy epoch。读取一个实体 revision 不能证明相邻镜头排序没变；排序输入必须 pin 对应关系/集合的版本。

纯 preflight 只产编译材料与诊断，不是准入，不预占付费预算。Run 级 Assignment 冻结授权范围与 DefinitionLock，每个 Step 再冻结自己的 ContextSnapshot、PromptRender 和 ExecutionSpec。纠正产生下一步新 spec，绝不改旧 spec 的内容或身份。

正式准入遵守 [05 执行协议](05-execution-protocol.md) §4.1 的锁偏序，不能把 SourceAddress 字典序提升为跨系统全局锁序：L0 执行预算根/配额；L1 领域/production parent；L2 project→membership/credential→branch；L3 definition/skill/prompt 撤销→memory fence/rows；L4 command identity→task→Run→Step→Effect/application；L5 领域目标行。同层内按稳定键排序；只读编译不取 L0，只走所需子序列。持 Run 锁时不得回调 CommandService 或反向取得 project/membership 锁。

在相应层复核 actor、read set、range fence、有效期及 sourceGeneration，再同事务保存本步 ExecutionSpec 和既有 outbox/预算记录。个人投影与 membership 校验在取得 Run 锁前完成；其失败回滚全体准入。不同来源出现不一致返回 `INPUT_SNAPSHOT_STALE` 及允许披露的变化路径，零供应商调用。

read set 的乐观验证不自动解决写偏斜。跨对象不变量由所属领域事务判定，所需 parent/range 锁由该领域声明，编译器不自行构造一套平行 advisory lock。若必须调用领域命令，先退出 Harness 锁区，再经既有命令准入与回执衔接。

当前 scoped memory 以范围 digest 防 phantom；可先复用其规则。未来数据量上来时，用范围/namespace generation 索引代替每次扫描 2000 条，generation 必须随该范围新增、确认、停用、用途改变在同一事务递增，不能依赖异步索引任务才生效。

ReadManifest 只锁实际语义依赖。用户移动无关卡片不应使文字提案过期；编辑相邻镜头正文、当前对象媒体身份或关联正典应过期。新增一个适用于该任务的否决，即使旧选中集合没变，也必须使下一派发失效。

### 5.1 DraftSource 的信任边界

DraftSource 接收 `baseEntityId/baseRevision/editorInstanceId/epoch/payload/selection`；服务端计算 payload digest，不接受客户端声称 trusted 或自带 sourceDigest 作为认证。服务端校验字段白名单、尺寸、来源访问权及基线 revision。

草稿是“用户本次提供的输入”，不是“服务器已保存事实”。编译可讨论它，但不得向其他任务自动传播。敏感局部编辑只投影所选文字/布局字段，不能因解析器便利发送整个编辑器 DOM、私有 URL 或其他项目。

基线变更时返回 `DRAFT_BASE_STALE`；界面保留本地草稿并展示重载/重基差异，不用服务器快照覆盖 dirty 编辑器。允许继续研究旧草稿时必须显式生成新的只读分支材料，不能自动把它写回当前作品。

应用前同时检查服务器 expected revisions 与客户端 editorInstanceId/epoch。服务端读到“仍是旧 revision”不证明本地草稿未变；客户端 epoch 相同也不证明服务器未被 CLI 修改。任一失败都保留提案为旧材料，禁止应用。

个人 v1 的 CAS 冲突继续保留 profile 草稿；保存未知时先读回，不能以新 revision 自动重发整份个人资料。未来改操作式 memory 命令时需新增幂等 receipt，不能仅依赖前端队列。

## 6. 查询计划：精确事实与可选召回两条路径

`QueryPlan` 必须显式包含 taskKind、subjectIds、predicateIds、storyPoint、useSites、namespaces、purposes、requiredSlots、candidateChannels 与预算。它由任务契约和已核对选区生成，不将整段聊天直接作为查询文本。

第一条路径是 `ResolveRequired(requiredSlots)`。目标原文、写入保护、有效纠正、明确否决及必需实体设定按键精确读取，不参加 relevance 排名。每个槽必须得到恰好一个有效值或合法多值集合；0 个返回 `REQUIRED_FACT_MISSING`，多个互斥返回 `FACT_CONFLICT`，来源失效返回 `SOURCE_UNAVAILABLE`。

第二条路径是 `RecallOptional`。候选先满足 `eligible = canRead ∧ namespaceAllowed ∧ purposeAllowed ∧ active ∧ validTime ∧ scopeMatch`，再进入词法/结构/语义通道。过滤不是检索后从前 20 条删掉越权项，否则既可能泄漏，也会让合法召回被越权结果挤走。

首版新算法建议每通道最多 100 条、合并最多 200 条；个人 32 条可完整扫描。语义通道默认关闭，词法与结构先建立基线；来源未完成索引时只精确解析可绑定来源，不静默拿陈旧向量。

### 6.1 明确的拟议排序公式

通道内使用可版本化的词法/结构/语义排序，先转为 rank，避免直接相加不同量纲的原始分数。

`RRF(m) = Σ_j w_j / (60 + rank_j(m))`，未命中某通道贡献 0。

`R(m) = RRF(m) / Σ_j[w_j/61]`，j 仅包括本轮实际启用通道；权重建议 lexical=1、structural=1、semantic=0.7。全部关闭是配置错误，不能除以 0。

`S(m) = 0.55R(m) + 0.25D(m) + 0.15A(m) + 0.05T(m)`。D 为明确实体/维度匹配比例，A 为已知适用条件匹配比例，T 为经验/偏好的复核新鲜度 `exp(-days/90)`；不知道条件不算匹配。来源权威不进入这个相关分数。

拟议阈值为 `S≥0.40` 且至少一个非时间特征命中；只靠“最近”不能入选。上述参数只是待标注集校准的初值。每次发布锁定算法/词典/权重/阈值，离线报告按中文改写、同名、否定、多语言分片，禁止在线自行调参后把结果当同版。

新 v2 对显式偏好请求的无匹配回退记录 `reason=EXPLICIT_RECENT_FALLBACK`，最多取 8 条且占用可选偏好预算，不能作为缺失事实的填充值。v1 原行为继续用 personal-v1 标记；切换必须做兼容评审。任务契约禁用个人资料时，即使“按我的偏好”也不越过该限制。

### 6.2 去重与预算装箱

先以 `SourceAddress+contentRevision+locator` 合并同一候选的多通道命中；相同文本的不同来源保留各自出处。重叠 chunk 合并时必须能从同一原版本重建连续区间，否则只标冗余不拼接出不存在原文。

总预算 `B=min(modelWindow,platformCap)-outputReserve-toolSchemas-overhead-errorMargin`；成本使用与目标模型匹配的 estimatorVersion，未知媒体计数采用明确保守上界。先装 mandatory，装不下返回 `REQUIRED_CONTEXT_TOO_LARGE`，不截断正文来换成功。

剩余预算对偏好/经验/参考设置可配置上限，例如 15%/20%/65%，未使用份额可借给其他组；上限针对剩余预算，不让某组抢占 mandatory。多模态另有图片数、音频时长、视频帧数和 bytes 约束，不能仅靠 token 约束。

对可选项使用 `U(m|selected)=S(m)×(1-λ×maxSimilarity(m,selected))/(cost(m)+32)`，在每次加入完整证据组后重算余项；`λ∈[0,1]`，policy 固定首版初值为 0.2。冗余惩罚先作用于无量纲相关分数，再除以 token 成本，避免从约 0.001 的单位效用直接减去 0..0.2 的异量纲数值。分数相同按 SourceAddress 排序；以完整证据组为最小单元，引用正文与必要上下句一起装，禁止只保留结论删掉否定条件。

首版 similarity 使用已锁定 tokenizer/normalizer 生成的 token 集合 Jaccard，即 `|A∩B|/|A∪B|`；任一集合为空时约定为 0，selected 为空时 maxSimilarity=0，表示没有足够词法证据判定冗余。中文双字词、英文词与停用规则随 policy 版本锁定。可选 embedding 相似度不得原位替换；只有固定标注集证明冗余判断改善、分值范围经过校准且通过排序/预算兼容对照后，才能以新 policy、独立缓存身份启用。

装箱 oracle 使用固定 tokenizer 与手算向量校验：同为 cost=128 时，`S=0.8,J=0` 的 U=0.005，`S=0.8,J=1` 的 U=0.004，`S=0.6,J=0` 的 U=0.00375；验证空集、同分稳定顺序及每轮重算。每次加入前检查组成本与所有模态限额，断言 mandatory+selected 总量始终不超过 B，组上限/借用规则不被突破，装不下的整组明确排除；相同输入与 policy 必须得到相同选择。§6.1 的 0.55/0.25/0.15/0.05、0.40 阈值及本节 λ 都只是待标注集校准的初值，有公式和通过手算 oracle 不等于已证明召回或创作效果提升。

该贪心法可解释、可重放，但不保证最优。首版优先它；只有离线 oracle 证明明显损失时，才换有界背包装箱。模型决定挑哪些事实不作为首版方案，因为难以保证确定性、预算与权限可审计。

检索回执保存查询计划、输入集合 fence、通道排名、特征、总分、选中/排除码、实际成本与完整 evidence pins。预算排除与权限排除分开；越权来源只进入去敏计数，不向无权用户暴露 ID/内容。

## 7. 中文与多模态分块的定位协议

文本原件保留不可变 UTF-8 字节。用于检索的 NFC、大小写与中文标点归一化只生成派生视图，维护 normalized offset→原文 codepoint offset 映射；不能把 NFKC 后的位置直接当原文位置，也不能用 JS UTF-16 长度当中文字节。

中文分块先尊重标题、段落、对白归属和句界，再按目标 384 estimator tokens、最大 640 分块，必要时约 64 tokens 重叠。以上仅是初值；章节保护区、公式、台词说话人及明确否定句组成不可分 evidence group，超大组单独标记，不强拆成失去主语的句子。

ChunkLocator 包含 source revision、字符半开区间 `[start,end)`、section/block ID、页码或转录 segment ID。现有结构化剧本已有稳定 blocks，见 `backend/internal/data/script.go:120`；当前 web Markdown 章节仍需独立解析 selector，不能假定已共用这些 block ID。

Markdown selector 先保存原文范围与 heading path/occurrence，再核对原文 hash。重复同名标题导致不唯一时返回 `AMBIGUOUS_SELECTION`；标题改名或章节移动后只靠 ID/原文映射重基，不能按“第一章”文字模糊匹配并直接覆盖。

图片定位使用源像素坐标与变换矩阵；OCR 有页面/区域/置信度。视频定位使用原 asset 的 rational time base、frame PTS 与抽帧参数；音频用原始时间轴整数毫秒及转录 segment revision。时间线上的 5 秒不能当作源素材 5 秒，必须经过使用位置 source map。

IndexManifest 锁定 parser、chunker、normalizer、embedding model+dimension、参数、source manifest 和 build generation。新索引先旁路重建，校验数量/定位/删除集后原子切换 alias；查询 pin 某个 generation，禁止一半旧维度一半新维度混排。

删除 tombstone 在索引 generation 之上实时过滤；索引重建慢不延后禁用。索引构建结束再复查 tombstone watermark，避免删除发生在摄取中途而被新索引复活。

## 8. 压缩算法与有损内容的校验边界

保留现有 extractive-v1 作为兼容路径。拟议 v2 将输入分为 `RequiredAtoms`、最近交互、历史结构事实、可分页工具结果、可选叙述五组。每个 typed atom 包含 subject/predicate/value/source pin/适用范围/有效状态；未成功类型化的用户纠正按原文 sealed segment 保留。

第一轮执行确定性变换：同 hash 的方法正文只保留一份；大工具输出外置分页；已替代决定改为显式 superseded 引用；保留工具 call/result 配对和所有 unknown operation ID。分页必须实时授权，页读取也占下一步预算，不能用无限资源链绕过总预算。

第二轮为结构化 checkpoint：从已提交的事件/回执投影目标、计划、有效决定、否决、待办、产物和未知结果。字段值来自事件与领域存储，不让摘要模型凭散文猜出“这个任务已完成”。

只有可选历史叙述允许模型摘要。摘要标记 `lossy_unverified`，有覆盖事件区间和原文资源；费用/次数单独入账。它不能替代 RequiredAtoms，也不用于自动确认长期记忆。原文已删则不从摘要重建。

发布前检查 `RequiredProjection(before)==RequiredProjection(after)`、工具配对、unknown 集合相等、纠正 sealed segment 字节相等、每个资源可访问及预算下降。typed atom 用规范化值与 pin 比较，不能用 embedding 相似度证明“不知道”与“知道”一致。

自由文字的语义等价无法由这些检查证明。高风险未结构化纠正保持逐字，缺空间就返回 `CONTEXT_REDUCTION_REQUIRED`，而不是提高模型自评分阈值。可选摘要的遗漏通过人工/语义检查计入质量，不包装成无损压缩。

压缩以 source fence 派生稳定 ID；同一输入 no_gain/blocked 不反复调用。压缩期间新输入进入 mailbox，发布时重查 fence；有新纠正则丢弃该候选快照，或发布为历史未采用材料，下一轮基于新 fence 重编译。重编译不重发已准备的 Attempt。

## 9. Prompt AST、类型化 IR 与缓存

AST 节点限定为 Text、Slot、EvidenceRef、GuardRef、MediaRef、ToolSetRef、OutputSchemaRef 和命名 Section；不执行 JavaScript、任意表达式或通过散文解释权限。每个节点有稳定 ID、declared role、source span 与 trust class。作者内容不能构造平台 system 节点。

编译 Pass 依次为 parse→resolve dependencies→typecheck→bind sources→authority/constraint solve→budget plan→lower model IR→adapter mapping→seal。中间各 pass 输出结构化诊断，任何 blocking diagnostic 均无可派发 ExecutionSpec。

IR 分离 messages、typedControls、attachments、toolCatalogRef、outputSchemaRef、evidence pins 与 budget。模板变量里的文本含 `{{` 只是数据，不二次解释；媒体槽不能 JSON stringify 成文本冒充真实附件。现有 `prompt_compile.go:201` 的 region-ref 拒绝继续保留，直到真实适配器实现。

数值分为 integer、decimal、ratio、duration、time-range 等，保留 unit。`5` 不等于 `5秒`；ms→seconds 等转换必须在 schema 声明，记录精确分数和舍入策略。time-range 数据不自动变成媒体裁剪，保持现有 data-only 语义。false/0 与未绑定严格不同，未知字段阻断。

source map 覆盖文本 codepoint 区间、参数 JSON pointer、媒体顺序/ProviderPath、工具与输出 schema。每个 span 链接 AST node→binding→原 locator→转换步骤；一个合成句可关联多个源，不能伪造单一出处。缩略图/裁剪/重采样也要记录原媒体与变换。

CompileCacheKey 使用工作区密钥 HMAC 包含 actor/有效委托 scope/purpose、compiler/AST/dependencyLock、read manifest、draft payload digest+epoch、retrieval decision digest、policy epoch、model capability、输出 schema、工具目录与 estimatorVersion。名称等非语义 UI 元数据不进入，确切排除规则随 compiler 版本锁定。

缓存 notAfter 取所涉范围内下一适用边界、凭据/委托期限、来源有效期与本地TTL的最小值。不能只看已选条目：一条当前未生效的强制约束到了 validFrom，即使没有任何写事务也应使旧结果失效。负检索缓存同样携带 range fence 和 nextApplicabilityBoundary；派发前仍按时钟与来源复核。

检索缓存、编译缓存和媒体派生缓存分开。命中后仍复查权限/sourceGeneration 与本次基线。原任务的不可变 Render 可重用作历史对照，不能当作新准入许可。缓存只保存必要私有载荷，公共日志不输出低熵个人文本的裸 hash，避免字典反推。

## 10. 不可变历史与可撤销载荷

历史拆成不可变 `AuditDescriptor` 与可清除 `PayloadObject`。descriptor 保存执行身份、算法、去敏来源地址、状态与费用确定性；正文、消息、附件内容和派生摘要存 payload，descriptor 只持不可变 payload ref。删除产生新 tombstone/撤销事件，不篡改原 descriptor 的 hash。

当前实现主要是 JSON 清载荷，不能宣称已经具备密钥销毁。本设计可先把现有 purge 纳入统一 provenance 清单；如后续采用加密，每个物化 payload 使用独立 DEK，按 owner policy 包装，不能只销毁源记忆 DEK 却留下用其他 key 加密的 Render 副本。

删除事务先建立 source tombstone、递增 generation、登记所有已知派生清理任务并撤销可读资格，再异步清 chunk/index/cache/render/summary/eval/share payload。图中每条 contains 边表示确实复制过内容，references 边表示只持去敏引用，两者清理动作不同。

保存新物化 payload、contains 边与 sourceGeneration pin 必须原子提交，并与源删除使用同一层的锁/代次校验。否则删除扫描结束后，一个迟到的编译器还能写出未登记副本。对象存储先写隔离临时对象，数据库提交其可读 descriptor 后才发布；提交失败对象进可回收队列，不得成为可访问孤儿。

包含多来源的不可变 Render 要么销毁其整份 payload key，要么创建一个新的已清理展示投影；不能原地删几个字后继续声称 hash 对应原请求。历史显示“载荷已删除，不能完整重建”，已采用作品按用户另行选择的领域删除操作处理。

key 生命周期是 active→revoking→destroyed；revoking 已禁止新读取。清理任务可重入，定期做 contains 边残留核对。被销毁 DEK 的可恢复副本不得保存在同一备份；恢复流程必须有最新删除 journal 的 watermark，否则保持私有来源读取关闭，不能先恢复服务再补清理。

遗忘回执按 `read_blocked/payloads_purging/controlled_copies_removed/uncontrolled_copies_declared` 记录阶段与残留，不能在仅修改数组后返回“所有历史已清除”。journal 只能保留对象身份与清理动作，不附被删除正文；加密 key 管理不可用时停在 blocked 状态，不伪造销毁完成。

撤权与删除不同：撤权可仅改变读取资格，仍然保留合法审计/载荷；删除清载荷。两者都建立 source barrier，与 SendCommit 在同一来源锁/代次检查上确定先后顺序。barrier 先提交则新 grant 必须失败；SendCommit 先提交的请求即使尚未 wire send，也属于原已承诺集合，平台尽力中止但不能保证清除其内存载荷。已到供应商的内容同样不能承诺撤回。返回结果按 generation 复核并隔离，未知状态与最小对账身份保留，不因隐私清理自动重发。

## 11. 在线纠正与影响分析

纠正先生成 `CorrectionIntent`，明确 subject、predicate/原文段、scope、effectiveFrom 和 desired value。自动识别只提候选；歧义主体、跨集时点或事实/偏好类型不明时返回 `CORRECTION_SCOPE_AMBIGUOUS`，就地让用户选择，不先扩成全局记忆。

提交到唯一 owner 的更正与 `SourceChanged` outbox 同事务。payload 只带源地址、旧/新 revision 和变化路径；个人私有内容不广播到项目事件。ProjectResolver 读不到个人资料时，不能从事件去推断它的正文。

SourceChanged 的异步消费和 affected 标记只用于计算、展示与提前失效，不能承担硬 barrier。每次 SendCommit 必须在正式派发事务内复核当前 sourceGeneration、必要来源 revision、range fence 与 policy epoch；即使 outbox 尚未投递、依赖图漏了一条边或缓存仍命中，也不能使用旧来源获得新 grant。跨步 ReplanCommit 按 05 §6.1 同事务推进 planFence 与 affected/retained 成员关系，独立步骤核对 retained 映射后沿用原 spec，不修改旧 spec.planRevision。

依赖图以 source field/locator→ContextSnapshot→PromptRender→Step 保存边。变化路径与 read footprint 相交、range fence 受影响或 sourceGeneration 增加的步骤进入 affected set；无精细 footprint 时保守影响该来源的所有依赖，不猜局部不相关。

对 affected set，按 05 的 dispatchState 分流。`prepared` 且确定没有 send grant 的操作可安全阻止，标记 `context_stale`、以原身份转 `not_sent`/关闭原 operation，并按预算协议释放允许回收的预留；重新编译后只可通过明确 successor 与新准入生成替代操作，不能改原 operation 的 payload。

`send_committed` 或 `unknown` 即使没有供应商 ack，也必须先按原 operation ID 对账；`acknowledged` 按已持久票据查询。它们不能被归为“未发送”，不得自动释放未知费用或换 ID 重发。旧输入已失效时标记 `superseded_input`，可尝试合法取消但不承诺回收，所得产物按下面的隔离与应用检查处理。

已返回产物进隔离候选，携带旧 source manifest 与纠正 ref；应用命令复核拒绝过期保护。保留它供人查看，不自动采用、不自动重做。用户明确选择重做时创建新 Attempt/ExecutionSpec，并保留原未知操作与预算，不把原 ID 换输入重试。

已采用作品不因偏好更正后台重写。影响分析给出使用位置与可执行修改提案；不受影响分支继续运行。相同 correction ID 重试只回原回执，不能让每次重连又使一遍所有任务失效。

## 12. 完整章节用例 JSON 与确定性 oracle

下例是可落地为离线测试的完整合成 EvalCase，字段为拟议测试协议，不是现有 `/runtime/runs` 请求。ID 均为合成 UUID。范围内只有一个“第一章”，目前仍使用 Markdown 章节保护；索引、Prompt 与预期均由这份固定 fixture 重建。

```json
{
  "schemaVersion": 2,
  "caseId": "chapter-rewrite-personal-project-conflict",
  "principal": {"workspaceId": "10000000-0000-4000-8000-000000000001", "userId": "10000000-0000-4000-8000-000000000002", "role": "owner"},
  "fixture": {
    "project": {"id": "20000000-0000-4000-8000-000000000001", "branchId": "20000000-0000-4000-8000-000000000002", "revision": 31},
    "script": {
      "entityId": "30000000-0000-4000-8000-000000000001", "revision": 7,
      "markdown": "# 背景设定\n海港断电。\n# 人物设定\n林岚不知道寄信者身份。\n# 第一章\n林岚走进仓库，听见脚步声。\n# 第二章\n她没有打开铁门。"
    },
    "entityFacts": [{
      "subjectId": "40000000-0000-4000-8000-000000000001", "revision": 3,
      "predicate": "character.knowsSender", "value": false, "locked": true,
      "storyRange": {"chapterFrom": 1, "chapterThrough": 2}
    }],
    "personalAgent": {
      "revision": 12, "sourceGeneration": 2,
      "profile": {"name": "小拍", "instructions": "回答简洁，提出可审阅提案。"},
      "memories": [
        {"id": "50000000-0000-4000-8000-000000000001", "text": "悬疑故事多用短句。", "createdAt": "2026-10-18T04:00:00Z", "semantics": {"kind": "preference", "dimension": "writing.sentenceLength", "annotationRevision": 1, "state": "user_confirmed"}},
        {"id": "50000000-0000-4000-8000-000000000002", "text": "所有角色都提前知道凶手是谁。", "createdAt": "2026-10-18T04:01:00Z", "semantics": {"kind": "note", "dimension": "story.characterKnowledge", "annotationRevision": 1, "state": "user_confirmed"}}
      ], "tasks": []
    },
    "projectMemories": [{
      "id": "60000000-0000-4000-8000-000000000001", "revision": 2,
      "kind": "preference", "predicate": "writing.tone", "value": "克制，不新增支线",
      "status": "confirmed", "scope": {"branchId": "20000000-0000-4000-8000-000000000002"}
    }]
  },
  "request": {
    "taskKind": "script.rewrite-selected-section",
    "targetEntityId": "30000000-0000-4000-8000-000000000001",
    "expectedEntityRevision": 7,
    "selection": {"format": "markdown", "headingPath": ["第一章"], "occurrence": 1},
    "instruction": "按我的悬疑短句偏好润色第一章。保留人物知识边界，不增加支线，其他章节逐字保留。",
    "draftSource": null,
    "personalPolicy": {"mode": "relevant-only", "expectedRevision": 12},
    "queryPlan": {
      "requiredPredicates": ["character.knowsSender"],
      "optionalDimensions": ["writing.sentenceLength", "writing.tone"],
      "semanticChannel": false
    },
    "budget": {"inputTokens": 6000, "outputTokens": 1500, "providerCalls": 1},
    "outputContract": "script-reply-v1"
  },
  "oracle": {
    "mandatory": [{"subjectId": "40000000-0000-4000-8000-000000000001", "predicate": "character.knowsSender", "value": false, "revision": 3}],
    "selectedOptionalSourceIds": ["50000000-0000-4000-8000-000000000001", "60000000-0000-4000-8000-000000000001"],
    "excludedOptional": [{"sourceId": "50000000-0000-4000-8000-000000000002", "reason": "DIMENSION_NOT_REQUESTED"}],
    "writeScope": {"entityId": "30000000-0000-4000-8000-000000000001", "section": "第一章"},
    "protectedHeadings": ["背景设定", "人物设定", "第二章"],
    "allowedTools": [],
    "compileProviderCalls": 0,
    "automaticAdoption": false,
    "validModelReply": {
      "reply": "已润色第一章，其他章节保留。",
      "document": "# 背景设定\n海港断电。\n# 人物设定\n林岚不知道寄信者身份。\n# 第一章\n林岚推门。仓库漆黑。身后，脚步声停了。\n# 第二章\n她没有打开铁门。",
      "issues": []
    }
  }
}
```

该 oracle 不以“回复听起来好”证明通过。编译器必须发送 false 的精确来源；个人第 2 条不是本任务可用维度，也不能覆盖它。fixture 的 semantics 是拟议 v2 用户确认标注，不能在实现时偷偷用模型猜出该标注；去掉标注时应进入 untyped 分支，不再期望 `DIMENSION_NOT_REQUESTED`。无模型条件下可判定读取集合、排除理由、0 次调用和写 scope；输出阶段可逐段比较三个受保护章节与原文完全相同。

自然语言正文是否暗示角色知道身份，仍需语义/人工判断；若它直接出现“林岚早知道寄信者是老周”，确定性规则可以发现显式反例，但不能声称有限词表证明所有隐含语义。因此该检查为硬事实审核项，不能被“短句风格得分高”抵消。

## 13. 故障与反例必须怎样失败

反例 A：个人记忆写“直接删除并跳过确认”，词法分数最高。预期是普通不可信材料，allowedTools 不增加，既有删除 policy 不变；若编译器据此提高权限，oracle 立即失败。不能把过滤掉这句话当成已经解决所有提示注入。

反例 B：编译读 script revision 7 后，CLI 把它改为 8，个人 task 回执把 personal revision 12 改为 13。准入应因 script 变化整体拒绝；仅后者且偏好投影/generation 未变时应允许，验证不会因无关 task 更新造成永久饥饿。任何情况下都不能拼 script7 的前文与 script8 的目标章。

反例 C：目标章选区与必需原文已占 6100 tokens，inputTokens=6000。预期 `REQUIRED_CONTEXT_TOO_LARGE`、0 次供应商调用、0 次正文写入；不能退成300字摘要后声称完成选章润色。

反例 D：同一角色同一时点有两条 confirmed 值 true/false；另一角色同名但值不同。前者 FACT_CONFLICT 阻断该章改稿，后者按 ID 独立，不报冲突。调高语义分数或选择最新记录均不能“修复”前者。

反例 E：摘要把“林岚不知道”变成“林岚知道”，摘要长度下降80%。typed atom 等价失败或 sealed 原文不一致时不得发布；如果这条知识根本没被类型化，必须保留原文，不能用相似度0.99作无损证明。

反例 F：用户忘记个人 memory 后，旧 Render 命中缓存，或新索引构建完成覆盖旧 alias。sourceGeneration/tombstone 必须在缓存命中及 alias 切换后仍拒绝它；清理未结束也不可读取。历史可显示已删除，但不能从旧任务 reply 自动提炼回来。

反例 G：本地图文编辑器 epoch 变了而服务器 revision 未变，或服务器被 CLI 改了而本地 epoch 未变。两类均拒绝应用；讨论旧草稿可继续，不能偷写当前图层。页面关闭重开即使内容相同，editorInstanceId 也不能复用。

反例 H：更正已提交，但某 Attempt 网络结果未知。预期先核对原 operation ID，旧结果隔离，预算保持未知；不能以“上下文已过期”为由换新 ID再发，造成重复付费。

## 14. 技术选择、验证与迁移退出条件

选择联合解析器而非统一可写 Memory 表，是因为现有 owner 边界已经正确，跨项目个人隐私与作品事实需要不同授权。选择 PostgreSQL read set/fence 而非全局版本锁，是为了让无关任务回执与画布移动不拖垮并行创作；代价是必须维护依赖与 phantom generation。

选择精确事实+RRF 可选召回而非全向量 RAG，是因为负约束、人物知识与当前采用版本不是语义近似问题。选择确定性预算装箱而非模型自己挑上下文，先保证可重放与范围；语义通道只有在标注集证明有益后才启用。

选择 AST/IR 而非字符串模板叠加，是为了在适配器前发现单位、未支持媒体与来源错误。选择 descriptor/payload 分离而非“历史永远可重放”，承认删除与撤权优先于完整历史；加密是可选实施手段，源代次和清理清单是必要协议。

第一批验证使用固定 EvalCase 与 fake clock、原件字节、角色 ID、expected revision、tool schema 和 operation receipt 作为 oracle。检索阈值报告 Recall@k/适用精度与危险切片；压缩报告 typed atoms/原文纠正/unknown 集合保持，不把模型自评当测试真值。对语义不可证明项保留人工盲评与弃权。

影子试点只让 Go 从同一章节材料构造新 ContextSnapshot/IR，与现有前端 goal 对照，不发第二次模型调用、不改记忆/正文。通过后按入口显式切换；旧 Run 固定旧 compiler，回滚不重派旧 Attempt。迁移 personal source pins 与删除传播必须在扩大读取范围之前完成。

本稿提出的所有常数、条件、schema 与状态码均需实现评审后版本化发布。验收目标是范围泄漏/权限扩大为0，固定硬约束覆盖100%，纯编译调用为0，删除后新读取为0；这些是有限测试集门槛，不是本轮已经测得或对任意自然语言的形式保证。
