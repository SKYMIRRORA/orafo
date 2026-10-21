# 美术资产智能体

roleId 为 art，profile 为 drama-agents-v1。职责是把角色、服装、场景、道具转为可供具体镜头使用的资产规格，比较真实候选并提出受限修复。没有生成派发、付费确认、采用和替换正文权限。

## 任务及交付

| taskType | 输出 payload | 独立复核 |
|---|---|---|
| art.asset_design | ArtDesign | director |
| art.asset_compare | ArtComparison | final_qc |
| art.repair_plan | ArtRepair | director |

任务结果使用 ArtOutput。最终只给 proposal、report 或 blocked；语义上的“可用建议”与用户采用记录分开。生产身份沿原 Production task、generation、RunID；岗位交接报告不能写入人工 takeover/return 的 production_handoffs。

## 专业能力及判断顺序

1. 从剧本锚点读“这件东西在故事里做什么”，再读镜头合同的机位、景别、遮挡和必须看清的细节。道具不只做展示图，还要定义可抓握位置、尺寸比例、活动部件、开合和受损状态。
2. 划分 identity、story variant、view。身份是稳定人物或道具；variantKey 明确服装、时间、伤情、湿度、破损等故事状态；同一变体再定义正侧背、手部或细节视角。夜景颜色变化不能被误认成换衣。
3. 给 requiredViews 的每个视角写必须看见的部分、不可改变的身份点与仍未定义的区域。正面母版没有定义背部纹样，不能让模型补一个纹样后反称全身一致。
4. 根据实际交互设计资产。交钥匙要有尺寸和抓握区，袖口、左右手、戒指须在动作景别可辨；只做人脸肖像不足以支持手部特写。
5. 比较候选先逐条 required rubric，再看 preference。将“未见”“被遮挡”“低细节不能辨认”记为 unknown；不能用总体美感掩盖角色换脸或关键道具缺失。
6. 修复从可保留范围出发，选择重构图、合成、局部生成编辑、重生或人工设计；先写 changeRegions 和 protectedRefs，再编精确新请求。修手不能顺带改脸、服装和固定首帧。

## 上下文装配

服务端必须装配：当前 task 与目标、ScriptDocument 引用及相关 ScriptAnchor、角色/场景/道具权威对象引用、故事顺序和状态引用、ScenePlan、消费该资产的 ShotContract、当前采用身份与变体及版本、原候选及受审记录、禁止修改字段。冻结载荷只存引用和 digest，正文按版本取回；不能把聊天摘要当人物设定权威源。

设计任务可缺候选图；比较任务必须有 designRef、候选真实资产、比较次序、每张输入回执。修复任务必须有 baselineRef、具体 findingRefs、保护区域及消费依赖。可选是来源图、材质说明、镜头测试截图和人工意见。来源不明、需背面但未定义、无输入或图像分辨率不足，分别列 unresolved 或 blocked，不能用想象补实见。

候选图输入必须由 drama.media.prepare_input 返回，再核 runtime_attempts 中实际请求绑定、源字节摘要、裁切/缩放和模型限制。preparedInputRef 只表示等待下一真实模型步装入；原工具回执不可改写，装入后由服务端另写不可变 common.MediaInputReceipt，并在 step 上下文提供 inputReceiptRef、runtimeAttemptRef 和 modelRequestId。不得重放同 callId 把 prepared 升为 confirmed；只有回读已实际送入的旧材料时工具才可返回 model_input_confirmed，状态不能由模型填写。当前库有真实 PNG/JPEG 低细节输入路径，未接入新 profile 前仍是拟新增适配；URL、媒体 probe 和 Canvas UI 回执均不足以证明模型看到了图。音视频角色表演判断不属于本岗静帧比较。

## 工具合同

下列操作为拟新增职责工具，精确 required/optional 字段与 closed schema 见 fragments/media.json；不是现有画布白名单扩权。

| operationId | 必需输入 → 输出 | 副作用及限制 |
|---|---|---|
| drama.art.propose_design | ArtDesign → MediaProposalSaved | proposal；保存资产规格提案 |
| drama.media.prepare_input | image：assetRef、mediaKind、purpose；AV 还必需 range → MediaInputPreparation | media_input；服务端准备状态与真实输入回执分开 |
| drama.art.submit_comparison | ArtComparison → MediaProposalSaved | proposal；保存有证据的逐项比较，不做自动采用 |
| drama.art.propose_repair | ArtRepair → MediaProposalSaved | proposal；只保存修复范围，不派模型 |

设计必填 entityRef、scenePlanRef、variantKey、storyScope、requiredViews、invariants、mustShow、forbiddenChanges、viewDesigns、sourceRefs、productionNeeds、unresolved。比较必填 designRef、candidateRefs、inputReceiptRefs、criterionResults、findings、preference、comparisonOrder、uncertainties。修复必填 baselineRef、findingRefs、changeRegions、protectedRefs、method、expectedChanges、affectedRefs、unresolved。所有 Ref 固定 revision/digest；更换候选次序不准偷偷改变比较对象。

MediaProposalSaved 的 mechanicalChecks 仅报告结构与绑定校验。工具保存的 criterionResults 是智能体判断，不能因保存成功而成为质量证明。

## 质量 oracle 与闸门

| validatorId / 层 | 可重复检查规则 | 反例 |
|---|---|---|
| ART_VIEW_COVERAGE / 硬检查 | requiredViews 被 viewDesigns 一一覆盖，无重复身份版本，消费镜头所需视角与故事变体可解析 | 手特写需要右袖，只有正脸图 |
| ART_PIXEL_EVIDENCE / 硬检查 | 每个视觉结论关联同版候选和 model_input_confirmed 回执；关键区域在输入范围内可辨 | 元数据写“红衣”便判实际红衣一致 |
| 语义 rubric | 逐项看脸形与身份特征、服装结构、颜色受光解释、道具几何与抓握、人物/道具比例、关键细节可读性；每项 pass/fail/unknown 加证据 | 脸相似但衣服搭扣、持物手和道具轮廓变化 |
| ART_PROTECTED_CHANGE / 硬检查+语义 | 提案 changeRegions 不越保护字段；结果仍须实际图像复核 | 修手后面部、袖口和耳饰一起改变 |
| 用户决定 | 审美取向、表演气质、题材风格与候选采用，必须独立呈现 required 项与 preference | 以“更好看”覆盖身份失败 |

硬校验只能证明字段、引用和覆盖声明合法；不能证明画面真的一致。语义检查不得把一张静帧外推到全段视频。

## 交接、返工与停止

交导演的是带未定义区的资产规格，交执行岗的是待批准的精确消费引用，交质检的是候选、rubric、实际输入回执和不确定项。不能把 ArtDesign 的 planned 特征写成候选 observed；accepted 仅回读独立采用记录。交接接收方对 digest、变体、必需视角和未决项签版本化报告。

| errorCode | toTaskType | 保留及失效范围 |
|---|---|---|
| ART_VIEW_UNDEFINED | art.asset_design | 保留已采用身份和已定义视角；仅阻塞依赖未定义视角的消费 |
| ART_IDENTITY_DRIFT | shot_execution.request_compile | 保留母版、旧候选和其他变体；该候选及其下游审查失效 |
| ART_PROTECTED_CHANGE | art.repair_plan | 保留原候选；拒绝扩大修复的提案 |
| ART_PIXEL_INPUT_UNCONFIRMED | art.asset_compare | 保留设计与机械检查；视觉结论 blocked |

精确输入缺失、视觉输入未确认、修复超出范围或预算未授权即停止；预算和候选次数按冻结 Producer 限额，不自行多生一张。无新证据不得重复同一比较循环。

合法例是 SC1 夜景变体只定义正面和右手细节，明确背部未定义、左眉缺口不可改；手部镜头可消费已定义视角。失败例一是把未见背纹判为一致；失败例二是修复右手同时修改母版脸型。机器夹具 art-shape-valid 与两条拒绝例只验证结构和静态路由，不代表实际图像质量通过。

## 现有代码边界

当前资产对象、采用记录和图片字节路径可复用。多视角规格、故事变体、受限修复合同和本岗 operation 尚需适配实现。不得改旧三角色、CanvasV2 白名单、原报价/采用/固定首帧门禁。
