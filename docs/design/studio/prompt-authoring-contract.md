# Prompt 作者工作台：AI01 / AI03 实施合同

初版日期：2026-09-16。本文件记录批准前的设计合同；2026-09-21已实现迁移034和有限Prompt作者链，实际通过/未覆盖项以 `docs/prompt-authoring-implementation.md` 与 `evidence/prompt-authoring/README.md` 为准。仅涵盖 Prompt，不改变 Skill、记忆领域或新增执行器。

## 1. 规格与本次闭环

已读主规格13.1、13.7、13.8–9、27.19与第三深设计1–2章、7章测试要求、AI01/AI03、12.5、UIAI05。AI01要求缺必填时定位到槽且零模型请求，修复后来源可追踪；AI03要求默认回退只影响新任务，在途Run保持原发布版。

本轮交付闭环为：空白/历史版副本 → 定义段落与有类型输入 → 明确样例与能力 → 零模型编译/诊断 → 保存不可变发布版 → 显式设置/回退默认 → 新Run解析并冻结 → 从Run读取实际版本与编译来源。对应PF19.2参数/槽位子集、PF19.3版本升级回退子集；不把整个PF、AI02实验、任意专业控制或Skill安装体系顺带标为完成。

## 2. 现有实现核对

| 入口 | 实际已有 | 本次缺口 |
|---|---|---|
| `studio/src/MethodsStudio.tsx:PromptAuthor` | 段落、4类变量、输入变更后旧预览隐藏、保存修订与发布 | 本机草稿不持久；切换会丢输入；新修订号由浏览器估算；发布和默认没有分离 |
| `studio/src/runtime-authoring.ts:exampleBindings` | 按变量生成示例值 | 自动填入咖啡店/数字5/true，不能代表用户绑定或真实缺项；新Prompt应空白 |
| `harness/compiler.go:ValidateBinding/Compile` | 十种名称的基本类型检查、单位、保护、未解析变量、上下文上限、禁止可执行表达式 | 第一错误只有文字；没有fieldPath/跨度；引用仅验证JSON形状；source map只有消息index，无法区分片段/结构参数/附件 |
| `harness/http.go:/prompts/preview` | POST纯计算，providerCalls=0 | 结果未落库、没有历史GET；预览和实际provider能力/引用解析不统一；客户可自填source/revision/trusted但不会成为可信事实 |
| `harness/memory.go:SavePrompt/Prompt` | 按ID+revision插入不可覆盖JSON，发布时Compile | 无definition/default指针、无CAS或命令回执、无服务器分配版本；失败/重入不可安全确认 |
| `harness/activities.go:executeStep` | Run内嵌Prompt原文，尝试存Render+请求；持久票据恢复 | 普通-ref/time-range一律拒绝；媒体另经专用ReferenceInputs；默认版本无正式选择入口 |
| `harness/reference_inputs.go` | 已确认Binding、Scope/branch、fixed/current、Take/Asset SHA、EXIF、人物/首帧真实网关映射 | 应复用这一条准备链，不复制第二套媒体解析或假装裸资产JSON是媒体输入 |

`cmd/api/runtime.go` 对只读身份的非GET统一拒绝。只读可以GET已保存定义、历史预览和原命令回执；本轮不偷偷改此权限边界。停止/撤权/归档、素材删除及项目暂停仍保留现行新制作准入检查。

## 3. 官方参考（2026-09-16核验）

- [LangSmith 管理Prompt](https://docs.langchain.com/langsmith/manage-prompts)：历史与当前内容分栏，版本差异和环境指针是分离动作。本产品采用“发布版”与“新任务默认版”分离；不引入无后端对应的部署环境导航。
- [Langfuse 数据模型](https://langfuse.com/docs/prompt-management/data-model)：版本不可变，label是可移动指针，缓存可能短时沿旧版。本产品在服务器事务内锁定默认指针，不能由浏览器缓存决定实际版本。
- [LangSmith 创建Prompt](https://docs.langchain.com/langsmith/create-a-prompt)：表达区与变量测试输入分栏。本产品编译按钮只进行静态/授权解析，付费测试是独立Run，不能复用其“Start即模型运行”的按钮语义。
- [Langfuse 变量](https://langfuse.com/docs/prompt-management/features/variables)：借用可见的双花括号名称槽，不支持任意模板代码。类型/单位/来源是ORAFO自己的显式合同。
- [W3C 错误识别](https://www.w3.org/WAI/WCAG22/Understanding/error-identification.html)：错误需用文本指出具体输入。本页顶部摘要链接到实际输入槽；焦点与滚动需在390实测，不能只有屏外Alert。
- [MiniMax 图生视频](https://platform.minimax.io/docs/api-reference/video-generation-i2v)：这里只核对既有适配器的首帧语义，不扩展新供方参数。最终允许值来自实际 `/runtime/capabilities`，来源链复用已验 `reference_inputs.go`，官方能力不自动等于本应用已实现。

上述为产品/技术取舍依据，未复制外部Prompt内容、服务身份或样例进入用户工程。

## 4. 版本与写入合同

### 4.1 身份

- Definition保持当前项目范围，字段`id/workspaceId/projectId/headRevision/defaultRevision/metadataRevision`。具体运行与引用解析另有明确branch，不暗中将主分支替换为当前默认。
- Revision保持追加不可覆盖，服务器在definition行锁下分配下一revision。载荷增加用途/模态、变量schema、稳定sectionID与顺序、受支持控制声明、输出合同、来源版本、contentHash/compilerCompatibility。
- 已发布内容只读；“从此版编辑”创建本机独立草稿，保存才建立新服务器草稿修订。发布由确切已存草稿和通过的编译测试快照创建不可变发布修订；不改已有revision载荷。
- 发布不自动设置默认。默认首次为空，需要单独确认；迁移旧定义不擅选最新发布版为默认。
- 设置/回退默认使用`expectedMetadataRevision + expectedDefaultRevision + targetPublishedRevision`，显示旧→新。目标必须是可访问且允许调用的已发布版本。默认CAS冲突保留选择，不自动读取最新后覆写。
- deprecate/revoke只改变独立调用可用性记录和未来准入，不覆写历史内容/已发送请求；本次先完成必要版本读/写/默认动作，若未做该生命周期完整UI不可填空按钮。

### 4.2 幂等与本机稿

所有写动作使用CommandEnvelope等价固定身份：commandId、类型、scope、actor、expectedRevision、canonicalPayloadHash。事务同写业务结果、命令回执与审计；优先调用既有CommandService，若runtime仓储需专有回执则必须同语义同事务，不能另建执行队列。

`GET /runtime/prompt-authoring/commands/{commandId}?projectId=...`只查授权范围，404/401/403保持unknown。可写同原actor且已GET404后，单独“重试同一提交”才重送完整原ID/body；核验永不POST。默认变更和发布都须具备此恢复。

复用`useLocalDraftJournal/LocalDraftLibrary`，scope包含user/workspace/project/definition；每表单独立ID，恢复新副本。绑定输入、模板内容、选定版本、当前预览关联和未保存字段分别明确。另一稿回执只能标记原ID/修订，不清当前稿。legacy无法解析的内容复制备份，不当空数据执行。

## 5. 类型、参考与来源

| 类型 | 本轮可执行表示 | 必须拒绝/说明 |
|---|---|---|
| text | 明确字符串，required默认不接受仅空白；可声明允许空白 | 未绑定不自动填样例；不从聊天推断 |
| enum | schema枚举中的确切值 | 未知旧值保留并报错，不换第一项 |
| number-with-unit | 有限JSON数字+声明单位，0有效；上下限来自schema | 空输入不能Number空串变0；单位不匹配不暗转 |
| boolean | 已绑定true或false，与未绑定三态分开 | false不能当缺失，未填不自动true |
| list | 限长、明确item schema的JSON数组/逐项表单 | 每项错误定位索引；不执行模板表达式 |
| structured-data | 明确schema的JSON对象，允许字段/必填/类型递归有限深度校验 | 非对象、未知字段及过深结构按schema阻止；不运行JS |
| object-ref | 授权当前方案对象的明确字段投影；保存实体ID、字段、实际revision与值摘要 | 名称不当身份；fixed旧实体修订无法真实取得时SOURCE_VERSION_UNAVAILABLE，不能拿最新冒充旧值 |
| asset-ref | 绑定已有已确认Brief ReferenceBinding，显示实际Take/Asset/hash/用途/版本策略 | 本轮只落image-01唯一人物identity或H3唯一firstFrame；产品/style/负向/区域/多参考不支持则阻止 |
| time-range | 授权源Take/Asset + 明确seconds区间；若只作为结构化文字输入需显式选择“区间数据”，source map声明未裁媒体 | 不能暗示时间裁剪已进入图像/视频供应商；未实现媒体区间适配阻止 |
| region-ref | 保留身份/源图尺寸/区域单位的schema与可定位diagnostics | 本轮供应商参考链不支持区域，显示不可执行，不伪装整体图或蒙版；专门图像编辑链仍独立 |

已确认事实和硬约束来自现有Brief/Domain resolver，用户自填`source/revision/locked/trusted`一律不升级权限。用户段落只可为用户表达或明示示例；系统职责、工具与运行事实是服务器只读section。若新值冲突，显示双方来源，必须在拥有权限的真实源字段解决。

输入绑定区明确区分本次值、定义默认和领域来源。默认值只有schema真正声明才使用，并在来源中列出；同级事实冲突阻止。媒体语义绑定不能被纯文字变量替代。旧模板中的引用变量保留可见，但在能力不支持时不能发布为“可调用”。

## 6. 编译快照与source map

建议独立`PromptCompileRequest`包含definition/revision或精确draftHash、projectId、branchId、targetObjectIds、goal、typedBindings、capabilityId、实际支持参数、明确memory选择策略。每次编译解析并冻结版本、访问范围、Brief/引用、能力模型和参数；不发模型、无作品变更。

返回`previewId/inputDigest/definitionRef/compilerVersion/capabilitySnapshot/bundleDigest/renderHash/messages/controls/attachments/sources/diagnostics/providerCalls=0`。diagnostic包含`code/severity/fieldPath/variableName/sectionId/range/inputSlotId/sourceRef`。一次返回全部独立缺项，顺序确定；点击摘要定位实际表单，保留输入。

source map用Unicode码点半开跨度指向消息片段；JSON Pointer指向结构化控制字段；媒体指向实际providerPath+附件序号及Binding/Take/Asset/hash/转换。映射分开模板文字、变量替换和附加运行材料。没有真实转换就写none，不用文件名/URL冒充来源。不在日志/公开API返回base64、签名下载URL、配置私钥指纹。

历史预览在受限数据库载荷持久化，可GET同ID重新读取；当前编辑变更显示“上次预览，输入已变化”，不可当新输入可提交。新编译生成新ID，旧快照不变。查看历史、重新编译、新制作三个动作分别命名。读完历史不产生新Run。

发布要求至少一个完整正常输入编译通过，并自动派生必填缺失/类型负例验证；测试只检查编译，不宣称模型创意质量。实际付费实验AI02另立项目；本次不添加不可执行实验按钮。

## 7. Run接线与默认回退

`CreateRunRequest`可新增`promptSelection:{definitionId,policy:'fixed'|'default',revision?,expectedDefaultRevision?,expectedMetadataRevision?}`及`promptPreviewId`。服务器事务内解析已发布版、校验预览内容/输入/来源/能力与当前授权，保存resolvedPromptRevision、immutable PromptRender/InputBundle引用和实际模型参数；不信任客户端传来的同ID不同正文。

显式预览了默认v3而提交前默认已改v2时，保留草稿并报默认来源变化；重新核对才允许提交。没有交互预览的授权API调用可按准入事务即时解析当前默认。已经accepted的Run固定v3；之后默认回退v2不会触发它重编或换版，新任务解析v2。

首次Attempt使用已冻结编译，最终实际请求若加入服务器历史/工具上下文，建立有basePreviewId的最终PromptRender并完整source map，不回写旧预览。最终Render是实际发送的唯一真源，InputBundle不存第二份成品消息。每次派发继续校验权限、源可用性、暂停和发布版撤销状态；默认指针变更本身不使已接收Run失效。

已存在ProviderJob优先只读回收，不能因默认/模板变更重发生成POST；无票据unknown仍不盲重试。迟到产物只进原Run候选，不改模板默认或用户Take选择。

根代理独审补充的事务约束：素材读取、EXIF解析等若在数据库事务外执行，准入事务必须按先前解析的同一Binding/实体/Take revision与Asset hash重新锁定并核验，不允许解析完成后默认套用已变化的来源。默认指针同样须比较用户核对过的metadataRevision及defaultRevision。素材内容寻址并不替代成员权限和领域来源版本校验。撤销Prompt只阻止后续新副作用，原命令回执、历史预览与已存在ProviderJob的只读回收仍按现有访问权限提供，不能为了撤销而使旧付费结果不可查询。

## 8. UI与文件边界

新独立`PromptStudio.tsx`替换MethodsStudio中PromptAuthor，Methods只做薄入口，Skill/Memory UI不改。专属`prompt-studio.css`、`promptModel.ts`、`promptSubmission.ts`与tests；新`harness/prompt_authoring.go`、`prompt_bindings.go`、`prompt_compile.go`及034迁移，旧Compiler保留明确兼容路径，不整文件覆盖Skill/memory。

四张设计范围：桌面作者/真实冻结预览；390单面板与缺必填定位；变量/参考/发布默认回退控件；缺项/来源变化/不支持/未知/只读/默认CAS状态板。重用已批准本机草稿库控件。先图审再产品实现，无假实验页、假成本、假在途任务数量。

## 9. 原始具体验收计划（逐项执行状态见实际README）

1. 纯编译：10类schema、空与false/0、重复名称、未知模板槽、单位、数组索引、UTF-8跨度、trusted注入、上下文硬上限；所有required定位稳定。
2. 真实PG：服务器分配版本、重复command等价返回、同ID异body拒绝、默认CAS双客户端、迁移无擅设默认、不同工作区/方案不能解析私有来源；历史JSON/hash不变。
3. 实际API/HTTP provider mock：无必填与unsupported零外调；修复后消息/参数/一张真实PNG附件的source map与收到字节SHA一致；rawURL拒绝；fixed/current引用变化规则不同；预览GET不编译不调用模型。
4. 实际Temporal：先接收v3 Run并暂停dispatch，默认回退v2，再新建Run；恢复后两个请求分别为v3/v2且历史Render可读。并发/worker进程重启不换版本、不重复POST；候选不自动采用。
5. 实际浏览器1440/1920/390：必填摘要点击定位、复制版与本机稿保留、全量文字/引用详情、发布不改默认、明确回退与CAS、真实丢回执GET、两标签外来回执不清稿、只读GET200/404与401/403区分。无需真实付费调用即可闭合AI01/AI03技术链；真人模型质量仍独立。

本节是设计时的完整计划，不能把下方实际README没有记录的项默认判为通过。新Prompt采用独立新截图和实际API/PG/Temporal证据，不复用旧作者截图冒充新工作台。
