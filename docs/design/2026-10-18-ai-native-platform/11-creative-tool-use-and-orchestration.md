# 创作工具调用与多工具编排实施设计

2026-10-18，第三轮设计。本文直接回答助手怎样操作本工程的剧本、角色、场景、镜头、音轨与图文，不再把 MCP 工具目录数量当创作能力。以下 ToolContract、ToolInvocation、自动串联与新 adapter 是目标设计，尚未实施；现存 API、前端接线、专用后台方法与未支持能力分别标明。

执行与权限遵循 [05](05-execution-protocol.md)，类型投影遵循 [07](07-capability-skill-release-protocol.md)。Q5 本机单人、R1–R6 顺序、原确认与明确采用不变；本文不运行服务、不调用供应商、不补 renderer 配置、不发送无绑定 adaptive、不自行编译成片渲染计划。个人 runtime 在另一会话建设中，不以新增文件存在证明本轮工具闭环已完成。

## 1. 工具必须操作作品，而不是仅改写提示词

用户说“让这个角色演第三镜”，目标至少包含角色身份、具体造型、第三镜对象、动作与场景。打开人物面板、在描述中写一个姓名、生成一张陌生人物图片，都不是这项任务的完整交付。

一次工具调用的产品闭环固定为 `选中目标 → 解析素材与使用位置 → 校验兼容/权限/版本 → 数量和成本预检 → 准入与派发 → 真实结果接管 → 绑定为候选 → 技术/内容检查 → 明确采用或局部应用`。没有媒体任务的确定性修改跳过供应商与候选生成，直接通过受保护领域命令应用。

节点选择不是授权。用户临时点到另一个节点不能改掉已准入工具的目标；拖入参考图必须形成可见输入槽与版本。对话里的“这个”先解析当前 selectionRef，歧义才问，不能取数组第一个实体。工具生成的图仍是 Take 候选；画布连线、Take 采用与 Clip 使用是独立事实。

四种执行类别必须在工具卡上分清。

| 类别 | 典型动作 | 是否调用模型/改变作品 |
|---|---|---|
| UI/read | 定位第三镜、查看候选、读取剧本、打开时间线 | 无生成；导航不写作品 |
| domain edit | 改文字层、关联角色、采用候选、剪取或变速时间线片段 | 领域命令写作品；通常无供应商费用 |
| local deterministic | 解码取帧、按固定计划混音、渲染/打包 | 计算与产物副作用；无生成模型，不等于零资源消耗 |
| media/model paid | 文稿推断、图片、视频、TTS、ASR | 独立 Run/Attempt 与用量；可能产生未知外部结果 |

“角色三视图”“漫画风”“多角度场景”首先是 recipe 的创作要求；只有模型实际收到受支持输入并产出检查通过的文件，才算完成。`prompt += 高清` 不能变成超分辨率工具，`prompt += 去字幕` 不能变成视频擦除器。

## 2. 真实工具盘点

状态约定为 **接通**＝当前普通入口有具体执行路径，仍需 live capabilities/授权；**后台**＝有明确领域/媒体实现但普通入口未接或该产品阶段未开放；**提示**＝只改描述/打开面板；**缺失**＝当前没有相应通用适配能力。源码存在不表示实际供应商配置与真实质量已验证。

| 创作工作 | 当前事实 | 可复用实现/确切缺口 |
|---|---|---|
| 构思、对白、剧本章节改稿 | 接通，文字 Run 与严格结果解析 | `script-assistant.ts`、`canvas-assistant.ts`、`runtime.ts:37`；服务端统一工具调用仍需接线 |
| 结构化故事/分镜方案 | 接通普通方案填充；另有后台结构化 outline/proposal | `film-run.ts:42`，`harness/story_outline_http.go:89/106`；文字方案不代表角色图和视频已生成 |
| 读取已有剧本并拆人物/场景/道具 | 接通制作准备，仅文字与对象/关联 | `script-preparation.ts:16–32`；poses/voices 仍是建议，自动出参考图链未接 |
| 角色全身图 | 接通普通人物出图，靠人物设定 recipe | `runtime.ts:66–75`；没有独立 fullbody 模型控制或自动身体完整性保证 |
| 正/侧/背、表情、姿态多视图 | 后台专用角色方法有5–12视图契约 | `domain/character_method_input.go:20–45`、`httpapi/character_method_runtime.go:108`；普通角色卡没有完整方法闭环 |
| 角色造型/look | 当前造型弹窗读取人物已采用图片 | `canvas-utility-panels.tsx`；可独立版本化的多造型选择与逐镜look绑定需补，不把一个人物的主Take当所有造型 |
| 场景空镜 | 接通场景普通出图，描述指定“无人物” | `runtime.imagePrompt`；模型可能画入人物，需内容审阅 |
| 场景多角度/空间站位 | 多角度按钮是提示；pose锚点与引用保存存在 | `model-catalog.ts:33`、`workspace-anchors.ts`；没有三维场景、相机标定或几何一致性保证 |
| 道具 | 可建prop对象、上传/采用参考、object用途引用 | `reference-bindings.ts:22`；普通镜头自动参考只取角色和场景，道具不会因此自动进入模型 |
| 系统声线/试听 | 接通voice文档、系统音色、逐句试听/采用 | `voice-profiles.ts:30/57/86`；Qwen系统声线，不是上传任意声音即可克隆 |
| 镜头关键帧 | 接通普通镜头出图，关联人物/场景已采用图可进参考 | `production.ts:124–140`；只取最多3个，不能据此声称所有关联均被消费 |
| 多图人物/场景参考 | 接通Seedream专用参考路径，最多3张原件 | `gateway/seedream_reference.go:58/93`；identity/scene/object是语义参考，无像素/身份绝对保证 |
| 单人物固定身份参考 | 后台/CLI可走image-01 pinned binding | `harness/reference_inputs.go:54`；仅identity，不支持把任意风格图冒充身份参考 |
| 局部蒙版编辑 | 接通图文已采用画面；服务端有保护合成 | `workbench.tsx:1504`、`gateway/protected_image.go:128`；原尺寸、源Take、mask与保护证据必须固定 |
| 文生视频 | 接通普通video Run；当前菜单H3/H3-Max | `runtime.ts:132`、`gateway/media_provider.go:75`；普通helper没有传首帧 |
| 图片→视频首帧 | 后台/CLI有H3 firstFrame适配；普通R1首帧链仍未接 | `reference_runtime.go:111/147`、`film_types.go:39`；必须真实绑定+审核摘要+adaptive，不能仅传referenceAssetIds |
| 首尾帧控制 | 缺失尾帧/混合参考适配 | `reference_inputs.go:70` 明确拒绝lastFrame；不能用两张图片拼成首帧模拟尾帧控制 |
| 续接上一段视频 | 缺失通用extend-video能力 | 可目标设计为取上一段真实末帧→下一段firstFrame；它是新段生成，不是模型原生续写 |
| TTS台词/逐句配音 | 接通直接speech与voice segment | `runtime.ts:149`、`speech_document.go`；每句≤600字符，声线版本与正文版本需核对 |
| 转录/时间戳 | 后台ASR+transcript领域链；dictation另有短音频输入 | `gateway/transcription.go:44`、`httpapi/transcript.go:13`；不能以输入框听写替代长片精确转录 |
| 字幕生成/编辑/SRT | 接通逐句字幕及SRT；有transcript preview/reconcile后台 | `caption.ts`、`film-export.ts:95`、`transcript.go:16`；字幕需匹配实际音频与使用位置 |
| 剪取/拆分/移动/候选替换 | 接通时间线领域编辑 | `timeline.ts:262/267/328`、`replace-take.ts:30`；不是重新生成视频文件 |
| 变速 | 后台clip.rate.set已实现；节点“变速”目前只打开时间线 | `data/clip_rate.go:40`；现FilmTimeline未提供rate控件，不能称按钮已完成变速 |
| 抽视频帧/尾帧 | 专用拉片/系列/长片封面有真实解码；通用镜头尾帧工具未接 | `media/reference_video_frames.go`、`long_video_cover_frame.go:44`；需封装源范围/PTS/输出登记 |
| 节点“抽出静帧” | 标签与执行不同，当前是已有图片推镜 | `projects.ts:35/91`→`clip.upsert`+`clip.picture-motion.set`；不是从视频抽帧 |
| 音视频分离 | 后台clip.audio.detach有探测与领域能力；节点按钮只写提示 | `httpapi/clip_audio_detach.go:19`、`media/clip_audio_detach.go`；不能以描述变化声称已分轨 |
| 音量/淡入淡出/拼接/混音 | 接通时间线音量/淡入淡出/组装；后台真实音频渲染与混音 | `timeline.ts:100/276/296`、`media/narration_audio_mix.go`、`httpapi/audio_delivery.go:54`；普通页面组装不是已导出独立音频/MP4 |
| 高清、去字幕、主体擦除、AI片头 | 提示；没有对应通用模型适配 | `node-prompt.tsx:22/193`；不得执行普通文生视频后标“原视频已增强” |
| 图文PNG/ZIP | 页面有导出调用，renderer配置缺口仍停机 | `poster-export.ts:39`；不能创建profile绕过当前边界或回一个假PNG |
| 成片MP4/音频文件 | 后台有固定render/audio plan与任务；普通短片MP4没接 | `httpapi/render_plan.go:30`、`server.go:196`、`audio_delivery.go:54`；当前校验/SRT不冒充成片 |
| 菜单里其他模型与音乐 | 名称已记录，多数ready=false | `gateway/model_catalog.go:32–55`；Seedance/Wan/Vidu/Eleven/Mureka名称和等待文案均不证明已接入 |

## 3. 从当前UI到真实工具的适配边界

`nodeStudioKind` 将script/character/scene/shot分为编辑器入口，不能直接决定生成模态。shot同时承载画面、视频、台词；用户说“改这句”时应绑定台词或字幕，不因为选中shot默认做视频。节点工具条统一输出 `ToolIntent`，不再用 `toggleIntent` 承担执行语义。

保留现有可用按钮，但迁移时给每项真实动作一个明确结果类型。打开时间线返回 `ui_opened`；改变描述返回 `draft_updated`；开始视频返回 `accepted(runId)`；剪取返回 `domain_committed(commandId)`；导出只有实际文件校验通过才返回 `artifact_created`。

`ready`须联合模型适配、live配置、输入、范围和产品gate判定。当前model catalog中的summary/wait是菜单信息，不是SLA或供应商功能证明。前端不得以模型中文名、Prompt中的“超清/九宫格/多视角”自行构造未实现参数。

## 4. 12组面向作品的typed工具契约

以下ID为目标工具名；标出的HTTP路径是真实现有路由，统一加 `/api/v1`。工具wrapper新增但不复制底层生成、租约、幂等和候选存储。`P/B/E/T/A/U`分别表示项目/分支/实体/Take/Asset/Clip使用位置，均为真实UUID引用；省略的鉴权、修订、命令外壳必须由可信adapter补齐，不能由模型自报。

### T01 `workspace.inspect_and_locate` · UI/read

输入 `{projectId,branchId,selector:{kind:entity|shotNumber|take|usage,id?|number?},open:details|candidates|timeline|none}`。先从快照按真实shotNumber解析，输出 `{selectionRef,entityRevision,adoptedRefs,usageRefs,uiAction}`。

读取复用 `GET /api/v1/projects/{P}?branchId={B}`；节点详情用 `GET /api/v1/projects/{P}/entity-details/{E}?branchId={B}`。定位/打开面板只调用Workbench现有 `focus/openTimeline/openCandidates`，不发送写API。多条第三镜、当前分支不含对象则 `TARGET_AMBIGUOUS/NOT_FOUND`，不猜数组下标。

### T02 `script.propose_structure` · media/model paid

输入 `{scriptRef,sectionSelector,task:idea|outline|rewrite|production_breakdown,instruction,outputSchemaRef,protectRefs}`；输出带sourcePin的文稿/结构候选，不直接称角色图、分镜图已创建。

当前通用执行为 `POST /api/v1/runtime/runs`，`modality:text,mode:delegate,goal,budget.maxSteps:1`；真实结构化outline入口为 `POST /api/v1/runtime/projects/{P}/story-outline-runs`，其Brief/idea/run/session字段按 `CreateStoryOutlineRunRequest`。不能把通用goal DTO投到outline入口。制作准备复用 `script-preparation` 的subjects/segments/poses/voices/evidence校验，独立复核另计一次文字请求。

失败包括源章节改变、未覆盖beat、引用编造、讨论被误判写稿。provenance保存原文hash、section定位、template/schema版本、原Run、人工采用；明确修改才通过T03写作品。

### T03 `document.apply_patch` · domain edit

输入为判别联合 `textSectionPatch | posterTextLayerPatch | entityDescriptionPatch`，必须有base revision、准确字段/elementId、beforeDigest、after内容与保护字段。输出 `{commandId,newRevision,changedPaths,protectionReport}`。

复用 `POST /api/v1/projects/{P}/commands` 的 `entity.update`。图文写 `payload:{id,properties:mergedCurrentProperties}`，由 `designProperties` 保留layout/layouts及所有非目标元素；因为properties整份替换，禁止仅发一个text字段。文稿重建完整候选但未选章节逐字相同。T4事务commit前比较保护集；冲突保留候选，不重新付费写稿。

### T04 `shot.bind_subjects` · domain edit

输入 `{shotRef,characters:[{characterRef,lookRef,adoptedImageRef}],sceneRef,props?,pose?,voiceBindings?}`；输出实际关系/Binding回执及未接入槽位，不能只返回一条画布连线。

当前人物/场景关系复用同一commands入口的 `relation.create {sourceId,targetId,type:character_in_shot|location_in_shot}`；prop/pose/voice现有引用为 `reference.bind`，需真实源、固定Take/修订与适配的object/composition/audio/text用途。人物look独立槽与按镜头持久选择为目标扩展，暂用明确已采用Take且标legacy-single-look，不自动覆盖人物主造型。视频firstFrame只消费已核对绑定，不能替R1自行创建未经证实的绑定。

### T05 `image.generate_candidate` · media/model paid

输入 `{targetRef,purpose:character_fullbody|scene_clean|prop_design|shot_keyframe,prompt,size,count,styleRef,protectClaims}`；输出未采用的图片候选及实际尺寸。purpose选择Prompt recipe和检查，不伪装成供应商原生控制。

复用 `POST /api/v1/runtime/runs`，`modality:image,size,budget:{maxSteps:1,maxImages:1}`，每个实际候选独立runId。当前人物尺寸由 `imageSize` 给864×1152，项目16:9为1536×864；仍以该模型允许尺寸为准。fullbody检查头/脚与身体完整性，scene_clean检查意外人物；不合格可请求新候选，不能把原图改名通过。

### T06 `image.compose_references` · media/model paid

输入 `{targetRef,orderedRefs:[{role:identity|scene|object,entityId,takeId,assetId,sha256}],prompt,size,count:1}`；输出候选、provider实际消费清单和逐张来源，最多3张。若必需输入超过3，返回 `REFERENCE_CAPACITY_EXCEEDED`并给可审阅的分阶段方案，不能默丢第四张。

当前Seedream路径复用image Run的 `referenceAssetIds:[A1,A2,A3]`，服务端冻结原件。`reference_assets.go:18–21/92` 将这一入口每张图的内部Reference Role设为`object`；但`seedream_reference.go:145–151`的实际outbound仅有有序image dataURL数组，没有role字段。上面identity/scene是工具的来源语义及Prompt编号，不能声称此wire支持独立人物/场景控制；实发核对依据图片index及原件hash。identity单参考另有 `GET /api/v1/runtime/reference-inputs?...modality=image` 返回选择及审核摘要，随后Run带 `referenceInputs,expectedReferenceModel,expectedBriefDigest`。两种DTO不能混。专用Seedream要求原件PNG/JPEG、每图≤10MB、总≤30MB、方向1，实际错误保留为typed failure。

### T07 `image.mask_edit` · media/model paid

输入 `{targetRef,source:{takeId,assetId,digest},mask:{assetId,digest},prompt,sourceSize,protectedOutsideMask:true}`。先 `POST /api/v1/projects/{P}/assets` multipart上传mask，含purpose=mask、sourceAssetId；再image Run带 `admissionVersion:1,imageEdit:{sourceAssetId,sourceTakeId,maskAssetId}`及完整显式budget。

执行器复用 `PrepareImageEdit → provider edit → CompositeProtected`，验证输出解码/原尺寸/蒙版外零差异。当前图文入口只对已采用poster画面开放；普通shot/角色mask入口不能写成已接。模型失败、尺寸变化或保护失败不采用；保留源图、mask和原操作身份，provenance记录maskMeaning/recipe/像素检查。

### T08 `video.generate_candidate` · media/model paid

输入variant为 `text_to_video` 或 `first_frame_to_video`；后者必有 `firstFrameBindingRef,sourceTakeRef,reviewedBriefDigest,expectedReferenceModel`。输出原job/run和未采用视频、实际秒数/分辨率；`first_last_frames/extend_source_video`当前为不支持variant，不能降级到text variant继续花费。

text当前用 `POST /api/v1/runtime/runs` 的video对象。first-frame可复用 `GET /api/v1/runtime/reference-inputs?projectId=P&branchId=B&targetObjectId=E&modality=video` 审核后提交固定selection；或已有电影协议 `POST /api/v1/runtime/projects/{P}/film-runs`，`generation.kind=shot-video`且明确 `source/imageBinding/video`。不能互换这两种请求体。H3/H3-Max只支持一张firstFrame+adaptive；普通UI目前768P。本地`media_provider.go:81–88/134–145`接受H3整数4–15秒、Max整数5–15秒，配置标记仍为`adapter_implemented_live_unverified`；这只证明本地校验，不证明供应商逐秒档位或5秒真实成功。发布需核对当前渠道/版本的实际时长集合；若只支持6秒，明示申请6秒与预算，再取覆盖5秒的使用区间。保存`plannedUseMs/requestedDuration/actualSourceDuration/billedQuantity`四值，禁止把计划使用30秒写成已生成/已计费30秒。

### T09 `speech.generate_candidate` · media/model paid

输入 `{targetRef,text,voiceVersionRef,language,pronunciationRefs?,contentRevision}`；输出真实audio Take、durationMs、句文/声线digest。复用speech Run，普通请求 `speech:{text,voice,language}`；已保存voice文档用 `speechSegment:{documentId,segmentId,expectedContentRevision,voiceVersionId}`。

读取声线为 `GET /api/v1/runtime/speech-documents?projectId=P&branchId=B&entityId=E`，配置/句段用commands的 `speech.initialize/speech.voice.create/speech.save`；该文档候选采用用 `speech.adopt`。shot已有已采用画面时，不能用 `take.select` 配音把画面清掉，改为实际音轨使用和字幕动作。clone_voice/music/sound_effects无适配时拒绝，不能假借TTS完成。

### T10 `transcript.create_candidate` · media/model paid

输入 `{sourceAssetRef,language,granularity,sourceRangeRef?,usageRefs}`；`POST /api/v1/projects/{P}/transcriptions` 接收type=transcript.start的完整领域Command，服务端只允许当前项目，不接通用Run的speech正文。

读取 `GET /api/v1/projects/{P}/transcriptions?...`；生成字幕先 `POST /api/v1/projects/{P}/transcriptions/{id}/preview-captions`，范围变化后reconcile。输出segments、实际时间基、来源与审核状态，不从600字TTS时长估计ASR时间戳。音源变、漂移、provider unknown保留原转录任务；字幕应用进入T11。

### T11 `timeline.apply_edit` · domain edit

输入variant为trim/split/move/replaceTake/rate/volume/fades/caption/detachAudio/assemble，目标是usageId和track/timeline revision。commands映射为 `timeline.edit`、`clip.replaceTake`、`clip.rate.set`、`clip.upsert`、`clip.audio.fades.set`、`caption.upsert`、`clip.audio.detach`；执行前走现有 `sendLeasedCommand`，不用通用entity.update修改Clip。

trim payload `{operation:trim,usageId,startTick,endTick}`；split `{operation:split,usageId,atTick}`；rate `{usageId,playbackRate:{numerator,denominator}}`。rate当前0.25–4倍且可精确表示，保留源区间、调整片长并核对字幕。采用候选与替换时间线只影响各自对象，换片段不调用take.select。输出领域回执与新时序，不伪装为已经导出媒体文件。

### T12 `media.process_fixed_inputs` · local deterministic

受控variant仅为 `extractFrame | mixFixedAudio | renderFixedTimeline | exportSrt | exportPoster`；每种都有独立schema/adapter，不接受shell、任意FFmpeg参数或自造renderPlan。输入固定Take/Asset/range、理性数timebase、模板/profile版本；输出实际可解码文件与provenance。

SRT复用 `POST /api/v1/projects/{P}/exports {format:srt,branchId:B}`；图文复用 `POST /api/v1/projects/{P}/poster-export {pages}`，仍受当前renderer停机。音频用已有 `GET .../audio-render-plan`审核固定plan后 `POST .../audio-renders`；MP4用已有被核验render plan和 `POST .../render`，当前普通页缺plan不能自行编译补过。通用extractFrame暂无REST入口，先复用 `media/long_video_cover_frame.go` 等解码原语封装，明确新增adapter而非假称已有抽帧API。

### 结果附着、失败与可检查来源

以下失败码是工具层目标契约；底层原错误码/receipt同时保留，不能用统一“失败”擦掉是否已派发的区别。

| 工具族 | 成功结果附着到哪里 | 必须分开的失败及来源证据 |
|---|---|---|
| T01 | 对话定位回执，不新建Asset | `TARGET_AMBIGUOUS`；selection来源、branch、snapshot revision |
| T02 | 原章节对应文稿候选/制作准备候选 | `SOURCE_CHANGED/SCHEMA_INVALID`；原文hash、beat evidence、原文字Run |
| T03 | 原文档/文字层及命令历史 | `REVISION_CONFLICT/PROTECTION_FAILED`；before/after摘要、changedPaths、事务回执 |
| T04 | shot关系/固定来源Binding，不生成媒体 | `SOURCE_NOT_ADOPTED/ROLE_UNSUPPORTED`；关系方向、源Take与look版本、实际槽位 |
| T05 | 目标人物/场景/镜头的未采用Take | `NOT_DISPATCHED/PROVIDER_UNKNOWN/OUTPUT_INVALID/CONTENT_REVIEW_FAILED`；Run、实际模型、文件摘要 |
| T06 | 指定shot图片候选与consumed sourceMap | `REFERENCE_CAPACITY_EXCEEDED/SOURCE_HASH_MISMATCH`；有序原件摘要、outbound图片index/hash、内部Role与实际无role字段的投影事实 |
| T07 | 同一poster目标的新候选，不覆盖源 | `MASK_INVALID/DIMENSION_MISMATCH/PROTECTION_FAILED`；源图/mask/保护配方与蒙版外像素检查 |
| T08 | 指定shot视频候选 | `DURATION_UNSUPPORTED/PROVIDER_UNKNOWN/SOURCE_COVERAGE_SHORT`；首帧绑定、job票据、请求及探测时长 |
| T09 | 对应speech segment或独立音频候选 | `VOICE_UNAVAILABLE/TEXT_REVISION_CHANGED`；实际voice/model、送出全文、音频时长/摘要 |
| T10 | transcript及带审核状态segments | `AUDIO_SOURCE_CHANGED/TIMESTAMP_INVALID`；源区间、实际timebase、ASR原票据 |
| T11 | 原timeline上的特定usage/caption | `TRACK_LOCKED/RATE_PRECISION/SOURCE_RANGE_INVALID`；使用位置、源映射、修订与领域回执 |
| T12 | 派生文件及独立交付节点 | `PLAN_STALE/DECODER_FAILED/OUTPUT_PROBE_FAILED`；固定plan/source范围、实际PTS、产物探测 |

接管器以`runId + artifactRef`去重附着；重复poll、WebSocket重放或浏览器刷新不得重复创建候选。异步`accepted(runId)`只表示受理，工具卡继续读取原Run直到终态和真实Take/Asset可读；未得到产物时不允许后继工具把runId当图片输入。

preflight没有通用已接费用报价API。先从真实输入计算图片数、请求时长、音频请求数和文本请求数；金额未接时报`price_unknown`。若准入规则需要货币上限而无法报价，拒绝派发并指出缺报价通道，不能由模型编单价。重做、新候选、超出原量的临时TTS都重新计算差额；同一句临时声音合格后直接作为正式候选复用。

四个最小oracle分别是：保护改字的非目标properties逐字段相同；三参考测试捕获adapter收到的字节/hash/顺序；视频准入以真实支持时长集合和解码覆盖范围判定；时间线以每个使用区间覆盖并集、源界限及真实音频/字幕范围判定。UI中有绿色卡片、Prompt含角色名、max(endTick)=30000、供应商返回200，均不能单独替代这些oracle。

## 5. 参考解析与执行前检查，尤其“用这个角色演第三镜”

1. T01固定当前branch、用户点击的character实体和第三镜shot实体，记录选择源。若只是打开造型库而未选择角色，不能自动挑最像的人。
2. 读角色identity/已确认描述，解析lookRef。当前没有独立look实体时，绑定当前被用户明确采用的Take，保存legacy标记；多造型扩展后须固定look版本及所含图集。
3. 查Take属于该角色、状态有效且已采用，Asset有真实字节/MIME/尺寸/SHA；固定Take和Asset，不能拿菜单缩略图URL或Prompt中的“女孩”代替。
4. 读第三镜剧本段、动作、场景、先前已采用画面与Clip使用位置。明确是新增关键帧、替换当前画面还是只改cast关系；用户只说关联时不直接付费出图。
5. T04写真实character_in_shot关系，另存本次选定look/Take输入；scene同理。已有物体/站位锚点在输入清单可见，但只有该adapter支持且实际传入才标consumed。
6. 计算必需参考集合与顺序。共同例中robot identity+girl identity+street scene=3；不附上doorstep和所有prop。超3不是删最后一张，先请求缩小目标或给明确的分阶段构图方案。
7. 按Seedream语义参考或image-01单identity两条真实能力选择。要求多主体却只有image-01时，说明无法兑现，并给“只做已支持单人物试样/配置正确多参考渠道”的具体选择，不能静默纯文生图。
8. T06生成本镜候选，工具卡展开显示实际输入图片编号与角色、Prompt recipe、模型配置、size、数量和费用状态。先检查对象/解码/尺寸，再检查robot/girl服装、动作、空间站位；结果待审。
9. 用户明确采用后，领域命令固定该关键帧；若本镜已有Clip，只改变卡片主图不等于换片段，提供独立replaceTake动作。用户要视频才进入已核对firstFrame工具。

当前 `ProjectProduction.shotReferenceIds` 自动从人物/场景已采用图取前三个，是可复用解析起点，但不是完整look/prop/pose协议。目标adapter替换它的“截前三个”行为为显式容量检查和可见输入表。`referenceFacts` 只把名称/文字写入描述，不能作为媒体已消费的证据。

## 6. 自然语言应触发什么，而不是无条件再问模型

| 用户请求 | 第一个可信动作 | 后续工具/结果 |
|---|---|---|
| 看第三镜/打开它的候选 | T01按真实shotNumber解析并定位 | 只读UI回执，不生成 |
| 把海报这句改为“今晚八点见” | T03准确文字层patch | 无文字/图像模型；其他层/尺寸不动 |
| 这句话更有悬念 | T02针对选区提出文稿候选 | T03应用；不是重写整片 |
| 根据已有剧本做人物设定 | T01读剧本→T02结构化角色/资产计划 | 查重/建缺失对象→T05全身参考→审阅采用→T04；不能停在准备页称已完成 |
| 给女孩补正侧背 | 选当前女孩look，检查已有视图覆盖 | 已有有效视图复用，缺槽逐一T05/T06；三图视图不是一张九宫格即可自动认证 |
| 让机器人和女孩出现在第三镜 | 解析2个已采用identity和street | T04关系→T06关键帧；视频需另一步明确目标与确认 |
| 保持背景只改衣服 | 检查已有source+mask及保护要求 | 能蒙版时T07；无mask不能靠全图生成保证背景像素不变 |
| 把这段裁到2–4秒/1.25倍 | 解析usage及源/节目时间域 | T11 trim/rate，不再次花视频费用 |
| 接着这个动作拍下一镜 | 查旧视频Take/Clip出点 | T12真实取帧→审阅绑定→T08新段；说明不是原生extend |
| 给第4镜读这句，不要旁白 | 读台词及已选voiceVersion | T09一句候选，T11独立音轨/字幕；不增加旁白和音乐 |
| 视频变高清/把字幕擦掉 | 查是否真有upscale/video-inpaint能力 | 当前缺适配，返回具体缺项；可改导出尺寸但不能称恢复细节或去字 |
| 剪成一条片子 | 检查已采用候选、时长、音轨、字幕 | T11组装固定时间线→校验→有合法plan才T12；输出独立成片Artifact节点是目标设计 |

“做一版/重抽/再来一张”允许新的有界候选，不等于复用旧operationId；“查询刚才那次”只能查询原Run。unknown状态下“重试”先给原任务核对，取消请求本身不证明原供应商未生成。现 `production.retry` 中unknown先cancel再新launch的旧逻辑不能未经核验直接复用为安全工具重试。

## 7. ToolInvocation完整记录实例

以下是共同例第三镜关键帧的设计夹具，UUID/hash均为合成值，不引用用户真实资产，不是直接提交到现有API的额外外壳。真正发给runtime的body只位于wireRequest.body；主张Quote/plan/source pins等由可信adapter解析并冻结，模型不得填写批准事实。

```json
{
  "schemaVersion": "creative-tool-invocation.v1",
  "invocationId": "10000000-0000-4000-8000-000000000031",
  "toolRef": "orafo.image.compose_references@1.0.0",
  "executionClass": "media-model-paid",
  "intentRef": "10000000-0000-4000-8000-000000000001",
  "planRef": {"id":"10000000-0000-4000-8000-000000000002","revision":2},
  "caseRefs": {"shot":"S3","characters":["robot","girl"],"scene":"street"},
  "stepKey": "shot-03.keyframe.candidate-01",
  "operationId": "10000000-0000-4000-8000-000000000032",
  "scope": {
    "projectId":"20000000-0000-4000-8000-000000000001",
    "branchId":"30000000-0000-4000-8000-000000000001",
    "targetEntityId":"60000000-0000-4000-8000-000000000003",
    "targetRevision":7,
    "purpose":"shot-keyframe",
    "selectedUsageIds":[]
  },
  "arguments": {
    "purpose":"shot_keyframe",
    "size":"1536x864",
    "count":1,
    "prompt":"手绘漫画短剧第三镜。暴雨停电的老街，同侧横移中景，机器人稍在前、女孩在后，从屏左向右走过水洼，保持摄影机在行进轴南侧。机器人头灯照向路面；没有红提手灯，没有提前点灯。保留参考中的外形与服装。",
    "requiredRoles":["robot-identity","girl-identity","street-scene"]
  },
  "resolvedInputs": [
    {"slot":"robot-identity","role":"identity","entityId":"40000000-0000-4000-8000-000000000001","takeId":"71000000-0000-4000-8000-000000000001","assetId":"81000000-0000-4000-8000-000000000001","selected":true,"takeRevision":3,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","mediaType":"image/png","width":864,"height":1152},
    {"slot":"girl-identity","role":"identity","entityId":"40000000-0000-4000-8000-000000000002","takeId":"71000000-0000-4000-8000-000000000002","assetId":"81000000-0000-4000-8000-000000000002","selected":true,"takeRevision":2,"sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","mediaType":"image/png","width":864,"height":1152},
    {"slot":"street-scene","role":"scene","entityId":"50000000-0000-4000-8000-000000000001","takeId":"71000000-0000-4000-8000-000000000003","assetId":"81000000-0000-4000-8000-000000000003","selected":true,"takeRevision":4,"sha256":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","mediaType":"image/png","width":1536,"height":864}
  ],
  "recipeRef":"hand-drawn-story-shot-v1",
  "providerPlan":{"capability":"image.multireference","adapter":"seedream-5-pro-reference-json-v1","model":"doubao-seedream-5-0-pro-260628","maxReferences":3,"outputs":1,"internalReferenceRoles":["object","object","object"],"outboundHasRoleField":false,"outboundImageIndexes":[0,1,2],"semanticRoleControl":false},
  "quote":{"images":1,"videoSeconds":0,"audioRequests":0,"textRequests":0,"supplierCost":{"status":"not_quoted"},"credits":{"status":"not_integrated"}},
  "authorization":{"source":"existing-task-authorization","approvalRef":null,"budgetAllocationRef":"task-budget:shot03-image","sendGrantRef":null},
  "validation":{"schema":"passed","scope":"passed","sourcePins":"passed","referenceCapacity":"passed","preservation":"semantic-review-required"},
  "wireRequest": {
    "method":"POST",
    "path":"/api/v1/runtime/runs",
    "body": {
      "id":"90000000-0000-4000-8000-000000000003",
      "projectId":"20000000-0000-4000-8000-000000000001",
      "branchId":"30000000-0000-4000-8000-000000000001",
      "targetObjectId":"60000000-0000-4000-8000-000000000003",
      "goal":"手绘漫画短剧第三镜。暴雨停电的老街，同侧横移中景，机器人稍在前、女孩在后，从屏左向右走过水洼，保持摄影机在行进轴南侧。机器人头灯照向路面；没有红提手灯，没有提前点灯。保留参考中的外形与服装。",
      "modality":"image",
      "mode":"delegate",
      "size":"1536x864",
      "referenceAssetIds":["81000000-0000-4000-8000-000000000001","81000000-0000-4000-8000-000000000002","81000000-0000-4000-8000-000000000003"],
      "budget":{"maxSteps":1,"maxImages":1}
    }
  },
  "state":"prepared",
  "result":null,
  "postconditions":["image_decodes","actual_dimensions_recorded","candidate_attached_to_shot03","actual_reference_set_matches","selected_false"],
  "onUnknown":{"action":"inspect_original_run","runId":"90000000-0000-4000-8000-000000000003","allowNewGeneration":false},
  "adoption":{"mode":"explicit","commandType":"take.select","timelineReplacement":"separate-command"}
}
```

此例只承诺语义参考，不把“保留外形”标为像素保证。`prepared`不等于已发送，send_commit后才填真实sendGrant；supplierCost未报价与积分未接必须保留，不能给出伪精确费用。当前Run的旧operation身份由服务端adapter映射，不能把外层新operationId直接塞入旧接口未知字段。

终态记录另追加 `runId,providerRequestId,actualModel,sourceMap,artifactId/takeId/assetId,actualDimensions/duration,checks,usageCertainty,selected=false`。生成后刷新项目快照并核对目标挂载成功；图像字节存在但Take登记失败时只重接管，不重付费出图。

## 8. 多工具DAG与失败局部处理

```mermaid
flowchart LR
  S[读取已保存剧本] --> P[资产与镜头计划]
  P --> C[机器人与女孩参考]
  P --> L[老街与家门参考]
  C --> A[审阅采用与逐镜绑定]
  L --> A
  A --> K[6张关键帧候选]
  K --> V[采用首帧后6段视频]
  P --> T[3句TTS候选]
  T --> Q[实测句长与镜头节奏]
  Q --> V
  V --> E[固定时间线与检查]
  T --> E
  E --> R[独立成片文件]
```

robot与girl两个人物初稿可并行，street/doorstep两张空镜可并行；依赖相同look的六镜在参考采用后才开始。TTS可以与参考图/关键帧并行，前提是台词、声线、数量已授权；需要对白节奏的镜头先通过真实句长检查，再发昂贵视频。一个场景的关键帧不依赖另一个场景视频完成，不能把全片串成无必要的长链。

预算根为整次用户目标。共同例完整初次媒体量为4张参考+6张关键帧=10图、6段各覆盖5秒使用区间的视频、3次TTS；计划使用视频总长30秒，实际请求/生成/计费分别记录。若渠道只支持6秒请求，初批即为6×6秒请求、使用30秒，不能仍报请求30秒。文字结构/审阅请求单列，不隐藏为“免费规划”。不加未要求的旁白、音乐或道具图；重抽有独立新增数量。并发沿现有ProductionSpec的1–4并发与最多16任务边界，必要时以分阶段计划承载，不绕过上限同时建几十个无主Run。

质量失败与技术失败分开。人物画坏了是新候选请求；下载断线是接管重试；目标修订变了保留结果并重算应用；供应商未知只查原票据；取消后原job仍可能完成，保留隔离候选。独立已采用资产不因第5镜失败被清掉。

失败工具卡只提供实际可行的主动作。例如“第三镜女孩衣服错误”显示该镜候选与两条原identity，允许重做第三镜；不能默认重做全部角色与六镜。若修订女孩look影响多镜，先计算其真正消费边闭包，展示需要新关键帧/视频的镜头和差额，不动未受影响doorstep空镜。

## 9. 三条端到端工具序列trace

### Trace A 图文只改一句文字

| 步骤 | 工具与真实动作 | 作品/媒体结果与失败出口 |
|---|---|---|
| A1 | T01读取P/B、poster卡、16:9 layout、text elementId与当前properties修订 | 没有选中具体文本时展示现有文字层选择，不找图像模型 |
| A2 | T03把“今晚七点见”改为“今晚八点见”，可信patch保留字号/位置/图片/其他尺寸 | 无模型调用、无图片生成；revision冲突则保持草稿并重新核对 |
| A3 | commands提交合并后的properties，核对非目标字段逐项相同 | 返回真实commandId/newRevision；失败不显示已保存 |
| A4 | 预览更新；用户要求导出才T12 poster-export | 当前renderer配置缺口仍阻塞文件，改字本身已完成；不把JSON导出当PNG |

### Trace B 30秒手绘漫剧，关键帧到视频

共同输入为16:9、暴雨停电老街、送货机器人带迷路女孩回家、女孩为机器人点灯，6镜×5秒，3句对白无旁白。已有剧本时直接读取并复用，不重写用户正文。

| 步骤 | 工具序列 | 真实产物与目标缺接点 |
|---|---|---|
| B1 | T01读剧本→T02提取robot/girl、street/doorstep与6镜，核对beat覆盖 | 结构候选；如果实体缺失用commands entity.create建真实character/location/shot，已有ID不重复建 |
| B2 | T05分别制作机器人全身、女孩全身、老街空镜、家门空镜 | 4张真实候选；逐项审阅采用。当前可单卡制作，自动资产计划到生成串联需新adapter |
| B2a | T09在参考图制作时并行生成S1女孩、S2机器人、S5女孩的3句对白 | 先测真实时长与节奏；合格候选直接复用，不再额外生成一套“正式声音” |
| B3 | T04为第1–3镜绑定street、第4–6镜绑定doorstep，按实际演员配置identity | 输入明示；不是把所有4张参考喂每镜。缺人物图就回到对应B2槽，不把文字设定当图 |
| B4 | T06制作6张1536×864关键帧，每镜最多robot+girl+该scene | 6张候选，检查角色、灯、方向与场景后明确采用；只重做不合格镜头 |
| B5 | 每镜读取真实firstFrame binding及审核摘要→T08按渠道支持档位/768P/adaptive | 6个视频Run，各需覆盖5秒使用区间，实际请求与计费另列；普通UI首帧尚未接，先实施固定绑定adapter，不用text-to-video替代承诺 |
| B6 | 复用B2a已审阅robot/girl声线版本的3句候选；不加背景音乐 | 台词过长在B5前调整内容/时间分配，变更哪句只重做哪句，不暗中加速 |
| B7 | T11将视频/台词放画面/音频轨、写字幕，检查每句入出点与30秒范围 | timeline revision、真实使用位置；配音不清画面selected，替片段不重新take.select |
| B8 | T12按已核验固定plan产生独立成片Artifact并解码核对 | 目标交付是可播放MP4；当前普通MP4链缺接保留明确缺项，不能以6个视频文件宣称全片已导出 |

目标工具卡可在画布定位该步骤的真实输入、候选或独立成片节点，类似可读的制作日志；不从公开回放的卡片推断另一产品内部数据库或Agent框架。

### Trace C 电影连续性，上一镜动作接下一镜

| 步骤 | 工具序列与绑定 | 必需判断 |
|---|---|---|
| C1 | T01读取已采用shot02视频及其Clip源入点/变速/源出点，核对实际解码范围 | 取的是采用且正在使用的版本，不取最新未采用候选 |
| C2 | T12 extractFrame解码最后可见帧，登记PNG与实际PTS/timebase/decoder摘要 | 不能用duration−1ms猜帧；通用工具需封装现有解码原语；原“抽出静帧”推镜不满足 |
| C3 | 若下一镜同机位连续动作，审阅后将该PNG作为下一镜firstFrame绑定 | T08创建覆盖下一镜计划使用区间的新段，请求时长经能力协商；不是原视频extend，也不声称保留原音轨 |
| C4 | 若换机位，T06先制作新关键帧，按容量选择identity与当前场景/连续性参考 | 双identity+scene已满3槽，不能再悄悄加尾帧。需明确分阶段重构或换支持的能力，并审阅语义连续性 |
| C5 | T08用新关键帧做视频，检查动作方向/人物位置/光线/道具状态 | 不用整图相似度代替脸/服装/动作检查；局部问题只重做该镜 |
| C6 | T11在固定时间线上检查接点/声音，必要时做有意切换而非假装无缝 | 已有音频可淡入淡出/混音；无音乐输入不生成音乐。T12最终文件有独立检查与来源清单 |

同机位尾帧续段和换机位叙事连续性是两个recipe。两者都需要实际帧与已采用来源；首尾双约束模型尚未适配时，不能把尾帧提示写进Prompt就标“首尾帧控制”。

## 10. 代码落点与最小可实现切片

| 落点 | 具体改造目标 | 必须保留/可验收结果 |
|---|---|---|
| `web/components/canvas/node-prompt.tsx` | 工具按钮输出typed intent；区分打开面板、改草稿、真实执行 | 高清/去字幕等无适配动作不再显示为已处理；不删除已有生成/引用/上传入口 |
| `web/components/workbench.tsx` | `submitMedia/generate/openRepaint`前增加选择/模式解析adapter | 对同一shot区分image/video/audio；“用角色演第三镜”定位并绑定真实对象 |
| `web/lib/orafo/production.ts` | 将shotReferenceIds升级为返回完整resolved refs/缺项/超容报告 | 不默丢第4引用；现selected候选与原Run保留；未知不走盲重发 |
| `web/lib/orafo/runtime.ts` | 保留当前请求函数；新增typed工具请求builder与结果adapter | 通用Run/受保护编辑/film-runs DTO分开；firstFrame审核字段不能自动编造 |
| `backend/internal/harness/creative_tools.go`（拟增） | T02/T05–T10的准入与现有Run/DomainMethod适配 | 引用05/07；只编排已有API语义，不再实现供应商生成 |
| `backend/internal/harness/creative_reference_resolver.go`（拟增） | target、cast、look、scene、prop、pose、voice与使用位置解析 | 每个输入返回sourceMap/实际consumed/未支持原因，引用容量在派发前校验 |
| `backend/internal/gateway` | 使用既有capabilities/model catalog/Seedream/H3/Qwen adapter | 不依据菜单名称扩能力；无尾帧/upscale/voice-clone时明确unsupported |
| `backend/internal/media/creative_frame.go`（拟增） | 固定源范围/PTS的通用单帧与尾帧adapter | 复用现有安全解码/进程/预算原语；真实PNG、实际PTS和登记回执 |
| `web/lib/orafo/timeline.ts`与FilmTimeline | 接已有clip.rate.set/detachAudio并展示真实范围影响 | 打开面板不算执行；租约、track/clip revision、字幕needsReview保留 |
| `packages/cli` | 为已实现工具use case补typed入口/例子，继续raw目录兼容 | 同源schema/原ID/候选语义一致；不能把CLI可寻址当浏览器能执行Shell |

最小切片S1选择“已有人物+场景参与第三镜关键帧”：T01读取、T04已有关系和明确主Take、T06三参考容量校验、真实image Run、快照附着候选、检查与明确采用。它只改进当前单图链，不依赖完整作者平台，不开放后续方法入口。

S1验收使用独立项目、两个人物/一个场景和3份合成PNG，断言实际provider接收的原件顺序/摘要、目标shot、请求size、数量、候选未采用；第4个必需参考时零派发，源Take改变时拒绝旧输入，下载失败不重生成，采用后真实关系和take.selected均可读取。真实画质另按当前链路已有授权做一次有限验收，不以mock证明人物一致性。

S2实现“根据已有剧本做人物设定”的完整四参考制作链，分清已有对象复用/缺失对象创建/付费出图/人工采用；S3才接已核对首帧到单段视频；S4封装真实取尾帧与固定时间线交付。各切片完成独立用户结果，按原R1停机解除条件和后续产品阶段开放，不把整个愿景压成一个永远blocked的任务。

本轮只查源码与写设计。当前最紧要的缺口不是多注册几百个工具名，而是让选中的真实人物/造型/场景字节进入指定镜头、让每次工具调用留下可核对结果，并让多步制作最终交付实际文件。
