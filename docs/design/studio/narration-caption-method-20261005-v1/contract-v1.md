# 旁白与字幕方法 · 实施边界 v1

状态：Root 已批准领域边界；图片另行逐图评审后才实施新 UI。没有声称产品或真实供应商验收完成。

## 1. 目的与父版本

对应主开发文档 §13.4「旁白与字幕」、§13.3 Skill 包，连接 PF14.1/14.2、PF15.1/15.2 的已实现基础能力。输入文稿或可访问音视频，完成文字/说话人校正、词典、逐句试音、时间对齐、样式、混音和固定结果包。此批不声称完成全套声源分离、克隆、翻译、自动降噪或所有 PF14 高级混音能力。

后端独立父源为 sealed1003 `.local/backend-work-domain-image-material-20261005-v2`，源 manifest SHA `90838f67948591427b81cb2b7e84b100da17296c3b92e8d94077534d7a9c1af7`。前端只读父为 FE33；最终专有文件与最小入口 patch 由 Root 合并。C 已协调 migration **063**，不碰 060/061/062。禁止实际 provider、现有服务或 formal 操作。

真实来源 `skills/narration-caption/`，固定定义 `orafo.narration-caption@1.0.0`，包含 SKILL.md、skill.yaml、输入/操作/输出 schema、模板、说明、样例与不可变 manifest。显示为「旁白与字幕」。安装、启用、准入三道权限分别保持。不得用未安装的测试 fixture 冒充方法入口。

## 2. 一个执行器，五组实际阶段

扩展唯一 `Skill.DomainExecution` union：kind `narration-caption`，对应单一 typed `NarrationCaptionExecutionV1`；原 nil/旧方法编码和 hash 不变。只有实际 adapter 注册后才能进入 `ProductionDomainProfile` `narration-caption-v1`。不进入 G01 单图协议，不借 Story/Film origin，不新增调度器。

| 组 | 用户明确操作 | 真实阶段门 |
|---|---|---|
| 01 原文与说话人 | 固定原文，或固定 Take+音视频范围；媒体先转录，再校正文案与说话人 | 原件可读、精确版本/字节摘要；非空稳定句段；所有所用说话人明确确认。原始转录不覆盖 |
| 02 读音与声音 | 核对术语；文稿选实际声线版本；媒体选择保留原声或明确配音 | 无规则命中可明确不使用词典；命中时实际送读预览确认；不按同名换声线、不暗示 ASR 推断说话人身份可靠 |
| 03 逐句试听 | 明确生成本句、播放候选、采用本句；保留原声路线逐段回听 | 必须实际可解码音频。生成≠采用，候选默认未确认。选定 Take、送读摘要和质量确认绑定同句/同代次 |
| 04 字幕与混音 | 校正原时间；文字/时间分别确认；字幕样式与安全区、停顿、音量、淡化、显式背景音 | 所有应入内容的非空段逐一对应当前原件；真实映射、人工时点与当前文字；波形/时长只读真实媒体；音频预览来自真实合成 |
| 05 固定结果包 | 核对 WAV、SRT、源文稿/原转录、词典、对齐与混音清单，明确接受 | 读取实际输出字节与解码报告、完整内容/时码/作用范围校验、无未知与在途操作；部分结果不能显示完成 |

初版明确边界：1–120 个稳定句段；单个 ASR 原任务沿既有最大 500 秒限制；文稿上限 32,000 字，单句仍受实际 provider 的已声明限制；预算预览列出所需 TTS 数量、ASR 原时间长度、重做保留额度和本地合成次数，不截断输入。媒体较长时说明当前范围限制，不能悄悄截取或假称全片完成。

## 3. 两路来源与局部修改

输入是严格互斥 union：

- `manuscript`：本次明确填写的完整原话；可选从实际文字文档读取时，另固定该文档 ID、修订和完整文本摘要，不能选择目标后暗中读入目标正文。
- `media`：当前授权的实体、明确 Take/修订、Asset/SHA、已探测音轨和精确源区间。若复用已有转录，必须固定该 transcript ID/修订并证明其源 Take/Asset 与区间匹配；不能凭同名猜测。

入参还包含固定语言、目标（保留原声字幕 / 配音字幕）、输出范围、显式背景音选取、实际声线/词典选择和总预算。输出落点是独立音频实体/方法拥有的句段与使用位置，不代表读入其正文。

文稿路线用原 `speech.initialize/save/voice.create`，不为写稿调用文本模型。逐句 TTS 使用原 Creative Run、SpeechSegment pin、现有网关。拼接使用原 `SpeechAssembly`，保留每句实际样本边界及停顿。

媒体路线复用原 `transcript.start` 的 job/outbox/Temporal worker；方法记录原 job ID、固定 source、预算和回执，不再包一层声称已经转录的假 Run。原 Production 轮询读取这些原 jobs 的真实状态，不创建第二协调器。采用现成匹配转录时不再次请求 ASR。

配音的对齐以**已选定单句 Take**为单位：需要 ASR 时，每句固定原 ASR job；不是每改一句重新转录全篇拼接。保存 `speechSegmentID → [transcriptSegmentID...] → captionIDs` 的实际多对多关联，不能把两个 ID 域当同一身份。句内 ASR 时间是单句素材源时间，合成偏移来自实际 PCM/停顿，字幕时间按原整数/有理数映射。

更改文字/声线/命中词典：只令该句当前声音与其对齐待核验；其余句的 Run、Take、Asset SHA 保持。更改停顿只重新计算本地拼接及后续偏移，不重复付费 TTS。旧候选、已审修订和先前结果包保留。用户先看局部影响，再明确保存/生成/采用；原未知结果必须先核对，不能以重做绕过。

## 4. 字幕与混音必须真实

字幕以当前被用转录的全部应入非空段反向枚举，验证 text、source范围、Take/Asset、human_checked、实际使用映射和 needsReview；空字幕、少段、混用无关转录不能过。同一句可以拆成多个字幕块，需明确保存多对多映射及人工时间确认。原文、改字、送读替换和显示字幕分别保存，不偷把读音替换写进最终字幕。

仅支持已有渲染器能表达的样式/字体/分行、位置、安全区、增益和淡入淡出。不存在的情绪/重音/降噪参数不显示为可执行按钮。目标响度/峰值是核验目标，不冒充自动标准化；测量不足显示无法判定。

方法合成只纳入明确选择并审过的句段和背景音，不因项目还有其他音轨而全混进去。复用 `CompileAudioRenderPlanV1/RenderAudioDeliveryV1/MeasureAudioDeliveryOutputV1`，增加方法受限 projection/compiler：从授权真实行建立固定选择快照，保留真实身份和 source hash，未选条目明确排除。该 projection 不是伪造项目历史或回写快照。实际本地合成由原 Production→Creative 的领域本地操作执行，报告与包绑定该精确计划摘要。若已有通用 audio-export 不能安全接收此选择，不绕用全项目导出；专有 adapter 调相同纯 compiler/renderer，仍只有原调度器。

首版包的必选项：真实 `mix.wav`、`subtitles.srt`、`source.md` 或原 `transcript.json`、`alignment.json`、`pronunciation.json`、`mix-plan.json`、`manifest.json`；按原明确选择可附各句已用音频。**本批只实现音频＋字幕结果包，不包含成片视频**，安装方法与 UI 均明确这一点。字幕样式作为原件清单保存与预览，SRT 仅携带文字和时码，不声称它包含字体、位置或烧录画面。后续若支持原视频配新声轨，应另接最低适用节目渲染协议与固定 plan digest。纯音频方法不要求创建 Shot 或图像。

最终检查实际文件存在/可解码/精确 SHA、PCM 区间及停顿、字幕总范围/每段时码、原文与送读/显示文字的明确关系、声道/响度报告、未选素材缺席。人工质量确认由用户明确勾选，checker 的技术通过不代替听感/识别正确性。包 accept 在原父→项目/成员→branch 锁内重新校验当前依赖摘要，防止旧预览用于新源。

## 5. 后端边界与 API

新文件前缀 `narration_method_*`，独立 063 表包含 invocation、stage/item generations、actions/full receipts、source pins、alignment revisions、budget reservations、accepted packages。只在 union/registry、Run 严格 pin、command bridge 和 HTTP/OpenAPI 注册处提供最小 shared patch。

沿用既有私有 `domainCommandBridge` 六 hooks、原 Store.Execute 和 edit leases。严格 allowlist 操作映射原 primitives：声音文档/声线、词典/送读确认、选定句 Take、转录启动/校正/说话人/拆合、轨道/使用与字幕、样式/音量/淡化、固定交付。每次 plan 显示 exact before/after 集合和依赖；原完整 command receipt GET 恢复。禁止任意 primitive 注入，禁止使用普通自动 rePOST 队列。

计划 API 前缀 `/projects/{projectID}/narration-method`，由同一个 `Server.DomainMethods` 注入：

1. `POST /source-preview`、`POST /preview`：只读授权、固定 source/Skill lock、展开五组稳定 ID、预算与能力检查。
2. `POST /invocations`：稳定 invocation ID + 原 request + expectedPlanDigest；返回完整 typed durable admission。`GET /admissions/{id}?branchId`只读原证明。
3. `GET /invocations/{id}`：投影真实 stage、Run/job、候选/采用/对齐/包状态；他人 admission:null。
4. `POST /step-preview`、`POST /steps`、`GET /invocations/{id}/steps/{id}`：实际域命令完整语义回执。
5. `POST /sound-preview`、`POST /sounds`、专用原 sound receipt GET：逐句原 Creative Run 或明确本地合成；同一代次稳定 run/operation ID。
6. `POST /impact-preview`：改句/词典/停顿对当前实际句音/转录/字幕/拼接/包的精确影响；不改变现有候选。
7. `POST /stage-check`、`POST /accept-stage`、`POST /controls`、专用 receipt GET：人工确认与同 Run 暂停/恢复，已知失败才局部 redo，新代次预算重新占用。
8. `POST /package-check`、`POST /accept-package`，历史/records/ending 与新片采用 062 同一语义规则、各 profile 独立强类型回执，不借用 Story 类型。

所有 write 先本机持久+读回，再 POST；POST 丢回复只 GET 原完整回执，typed not_found 也只允许显式同 ID/同 payload 重试；accepted 本机失败不降 unknown。各入参 scope/current authority、完整 canonical/requestHash、实际当前修订与前后资源集合必须核验。父 Production 锁先于项目/成员/branch 和原 Run；不反向锁。

## 6. 验收与阶段交付

先后端纯 domain、真实 PG / loopback HTTP / 原 Temporal + synthetic HTTP 与可解码 WAV，再 FE schema/client/journal和已批准页面。真实供应商与浏览器属于 Root 独立验收。

- 两入口均能做到非空最终包；文稿不伪造媒体原文，媒体保留原声/原转录。
- 3 句含多说话人与术语；只改第 2 句或命中 1/3 句词典，其余 Run/Take/Asset SHA exact，变化范围与实际试听一致。
- 停顿变化不增加 TTS/ASR POST；选新 Take 只对该句重新对齐；偏移来自实际音频。
- drop POST reply、worker restart、降权/撤权、跨设备同 actor恢复、未知 provider、预算耗尽、迟到旧代次、ASR unknown均有有界实测。
- 真实媒体对全 PCM/字幕映射核验；非空反查、少段/跨源/旧声线/错词典/不同 SHA、陈旧 package checker 拒绝。
- 390px 无外层横向溢出，所有操作≥44px，文字≥13px；长句真实换行，列表/时间轴内滚动清楚；原声与候选同时存在时只播放一个。

## 7. 可核查现有代码

相对 sealed1003：

- `internal/domain/speech_document.go`：VoiceVersion / SpeechSegment / SpeechSegmentDigest（停顿不进 TTS 摘要）、SpeechSelectionCurrent。
- `internal/harness/speech_document.go:32` pinSpeechSegment，`:116` source/check guard；`speech_assembly.go:44/163/227` 固定采用与实际 PCM 拼接。
- `internal/data/speech_document.go:109/183` 保存局部声音稿与采用；`pronunciation.go:75/180/206` 实际规则/影响标记/确认。
- `internal/data/transcript.go:59` 未决原 job 门、`:382` caption source anchor；`transcript_resegment.go` 原拆合；`internal/transcription/workflow.go:216/322/424` 原请求 claim、保存、原回执恢复。
- `internal/data/story_method_caption_check.go:29` 现有严格整片字幕反查，供提取共同纯 helper，不传伪 Story action。
- `internal/media/audio_delivery_plan.go:14` 音频纯编译，`audio_delivery_render.go:59` 真实 WAV，`audio_delivery_measure.go:166` 实际响度测量。
- `internal/harness/production_domain_bridge.go` 原 adapter registry；`internal/workflows/production.go` 原 Production / Creative 子工作流与每秒 reconciliation。

相对 FE33：`VoiceStudio.tsx`、`PronunciationStudio.tsx`、`TranscriptStudio.tsx`、`CaptionStudio.tsx`、`AudioDeliveryPanel.tsx`提供可复用的实际控件与读取逻辑。新页面不能直接借它们旧自动提交途径绕过领域回执；复用视图/纯转换，专用 client 负责副作用。
