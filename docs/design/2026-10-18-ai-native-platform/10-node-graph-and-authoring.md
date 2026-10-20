# ORAFO 节点、作品关系与现场创作设计

> 2026-10-18 第三轮设计稿。目标是让一句话形成的剧本、人物、场景、镜头、声音和成片在画布上可找到、可制作、可局部修改，不把节点系统做成后端表的可视化管理器。本文只写设计，未修改业务、启动服务、调用模型或生成媒体。
>
> 本稿以当前 `web/` 与 Go 源码、主需求、画布深设计和既有 LibTV 实查为依据。所列“拟议”端口、节点定义和新操作均未实现。基本创作总控、现有对象编辑和合法 R1 制作链可以渐进接通；专业资产包、静态漫画、系列正史和作者平台分别守住 R2、R4、R5、R6 边界。图文文件、首帧视频和 MP4 的停机条件不因节点设计解除。

## 1. 节点系统必须帮助完成什么

共同样片为“暴雨停电的老街，送货机器人带迷路女孩回家，女孩为它点亮一盏灯”。目标是 30 秒、16:9、二维手绘漫剧，无旁白、三句对白，两个角色、两个场景、六镜各 5 秒。漫剧在这里是有动作、表演、对白与连续剪辑的动画叙事，不把六张静态图片排列冒充成片。

用户输入这句话后，创作总控应形成可审阅方案与真实对象，先做代表镜试样，再推进六镜。用户不必先手工搭完整 DAG、填写全部端口，或理解哪个后台服务处理任务。画布在用户检查来源、改某镜、换参考、返工声音时才展开专业细节。

成功意味着用户点开第 4 镜，能知道它用了哪两个人物图、哪个门口场景、哪句对白、哪条已采用视频和时间线哪一处；说“女孩的雨衣换蓝色，机器人和声音别动”后，只出现相关修改范围与新候选，原片仍可播放，用户可以逐镜比较和采用。

最终交付还必须是真实可播放文件。当前 MP4 链路未交付时，只能验收对象、候选与可编辑时间线，明确显示最后缺口，不能用 JSON 下载或六个播放器宣布影片已完成。

## 2. 当前页面已经有什么，具体断在哪里

| 当前实现 | 真实来源 | 对新设计的要求 |
|---|---|---|
| 主节点只有 script/character/scene/shot，poster 是 Shot.kind | `web/lib/studio.ts:6`、`:14`、`:18` | 不原地把 NodeKind 扩成全部后端类型；分开作品语义、媒体呈现与制作操作 |
| 主卡非 script 都按 imageCard 处理，图片候选单独挂卡 | `web/components/canvas/canvas-node.tsx:70`；`mapping.ts:197` | 视频/音频应有真实播放器、时长/波形；不能继续复用 img 假装全媒体节点 |
| 辅助画布已展示 prop/reference/audio/video/image | `web/lib/orafo/auxiliary-canvas.ts:8`、`:22` | 合并选择、视口、布局、引用与候选交互，保留已经存在的道具/站位/声线对象 |
| 主拖线只允许人物/场景与镜头，写两种 relation | `studio.ts:737`；`diff.ts:19`、`:221` | 先保留关系语义，再增加真正的输入槽；人物关联不等于媒体已经发送 |
| script→人物/场景与无关联镜头的线为前端合成 | `studio.ts:692` | 以淡色结构关系呈现，不能当成已保存绑定或可执行工作流 |
| 生成镜头时从关联角色/场景中最多取三张采用图 | `web/lib/orafo/production.ts:129` | 展示本次实际三张；第四张道具不能画实线后声称已使用 |
| 锚点可保存 fixed/current ReferenceBinding 并解析状态 | `reference-bindings.ts:7`、`:23`；`workspace-anchors.ts:113` | 端口复用这些真实引用，不建立另一份只存在前端的媒体关系 |
| 画面/台词切换复用同一 shot，台词写 notes | `node-studio.ts:5`；`node-prompt.tsx:79` | 当前兼容路径保留，逐句文档接入后使用稳定句段身份 |
| undo/redo 目前是最多 40 份本地 Project 快照 | `workbench.tsx:440`、`:448` | 不把本地快照当成服务器条件撤销，不能回滚真实调用和费用 |
| 当前 mapping 按 entity 聚合 BoardItem | `mapping.ts:248`、`:274` | 新投影必须用 boardItemId 标识摆放实例，entityId 仍标识作品，支持同物多处显示 |

这不是“节点缺几个字段”。目前作品关系、生成输入、辅助素材和执行来源分别走不同通道，用户看见的线与实际制作条件可能不一致。新设计先统一这些交互事实，再增加专业工具节点。

## 3. 哪些东西值得成为可见节点

| 对象 | 默认呈现 | 底层身份与现有字段映射 |
|---|---|---|
| Project/画布 | 顶栏与项目导航，不画巨型父节点 | ProjectRow/boardId/branchId；项目标题、brief、画幅与风格 |
| 剧本/文稿 | 文档节点，展开目录/编辑器 | 当前 story-tag 的 text entity，content 经 script-content 保存正文/兼容会话；结构化稿引用 script document |
| Character/人物 | 角色节点，身份摘要+采用造型 | entity.type=character；title/content；Take；身份资料独立版本 |
| Look/服装/表情/姿势 | 人物节点内的版本页签；需要对比时展开“造型版本”投影 | 复用 entityDetails 的 identity/costume/expression/pose 与 DetailPin，不造同名第二个人物 |
| Location/Set/场景资产 | 场景节点，空间基准与时段 | 前端 scene→entity.type=location；identity 空间与 environment 状态 |
| 剧情场次 | 文稿目录/镜头序列标题，按需展开场次集合 | script scene/block 与镜头引用；不和 location 合并，“雨夜门口”可用于多场戏 |
| Prop/道具 | 可反复引用时独立道具节点 | entity.type=prop；content、采用 Take、reference bindings；灯的摆放属于镜头/场景状态 |
| Shot/镜头 | 具有画面/动作/声音入口的镜头节点 | entity.type=shot，content=画面描述；properties.shotNumber/durationSeconds/movement/notes；角色/场地 relations |
| Line/对白 | 镜头内句段列表；需独立制作/多镜复用时展开对白节点 | 当前 notes 兼容；专业路径用 SpeechDocument/segment/voiceVersion；字幕另有 Caption 身份 |
| Image/Video/Audio | 独立素材节点，或作品节点中的已采用媒体面板 | 独立 image/video/audio/reference entity + Take + Asset；同一 Asset 可在多个对象引用 |
| Take/候选 | 对象候选抽屉与比较台；“展开此版本”才成为固定版本卡 | take.id/entityId/assetId/revision/provenance；不是复制新的图片文件或创作实体 |
| Reference/参考 | 输入筹码、来源卡或参考集合 | ReferenceBinding 存源/目标/角色/版本策略/范围；URL 只用于临时展示 |
| Clip/UseSite | 时间线条与“在片中第几处”标记；需要时展开使用位置卡 | clip.id/trackId/takeId/sourceInTick/rate；useSite 必须指向 Clip 等真实位置，不能用 Shot ID 代替 |
| 制作/处理步骤 | 默认折叠在结果下的“制作来源”；用户展开过程时显示 | PlanRevision/Step/Run 的投影，不新增可编辑的第二份执行状态 |
| Composition/成片装配 | 序列节点，片段条+整段播放器 | Timeline/Clip/字幕/声音修订；成片文件是独立导出产物，不能拿组合节点当文件 |
| Group/集合 | 纯布局组、引用集合、镜头序列、结果集合分别有外观与命名 | group 当前未实现；ReferenceCollection/顺序清单/ResultSet 不能靠一个视觉框混用 |

不默认展示 Token、Attempt、预算账本、原始 schema、每个文本字段或每次工具调用为节点。用户应看见可以继续创作的对象与必要制作步骤；诊断细节从对应步骤展开。

同一人物的正面图、雨衣造型、声线不是三个互不相干的“角色”。它们分别是 Character 的媒体候选、状态版本与声音角色绑定。换造型不能把人物关系、姓名与声音一起复制成新人物。

## 4. 三张图分别回答三个问题

**作品/来源图**回答“这是什么、用了谁、从哪来”。人物出现在镜头、某张图作为身份参考、视频派生尾帧都属于这里。叙事关系可以成环，例如两人互相认识；来源派生关系必须保持版本有向，禁止一份输出把自己当前版本作为祖先。

**制作依赖图**回答“什么做完后才能制作什么”。只有明确计划的输入输出依赖进入该图，需无环、有终点、能处理失败/等待。两张内容卡连着不等于自动排任务，拖一个视觉组也不开始六次生成。

**时间线**回答“成片哪个时间播放哪个版本”。Clip 有轨道、入点、时长、源范围、速率和声音关系；Shot 可重复使用，两处 Clip 可以选择不同 Take。工作流纵向位置和分镜编号都不能代替剪辑时间。

```mermaid
flowchart LR
  Script[故事文稿与六镜方案] --> R[机器人 Character]
  Script --> G[女孩 Character]
  Script --> L1[老街 Location]
  Script --> L2[门口 Location]
  R -->|身份图 fixed Take| P4[第4镜画面制作]
  G -->|雨衣造型 fixed Take| P4
  L2 -->|场地 adopted image| P4
  P4 -->|候选未采用| T4[第4镜图片 Take]
  T4 -->|明确采用后首帧绑定| V4[第4镜视频制作]
  V4 --> VT[视频候选 Take]
  Line[女孩L3 第5镜对白与声线] --> Speech[配音候选]
  VT -->|选择使用版本| C4[时间线 Clip C4]
  Speech --> AC5[第5镜声音使用位置]
  C4 --> Timeline[30秒序列]
  AC5 --> Timeline
  Timeline --> Export[成片文件 当前仍受导出能力限制]
```

图中 P4/V4 是过程投影，不是把 Shot 再建两遍；T4/VT 是不同模态的 Take，C4 是独立使用位置。导出箭头是目标链路，不能据本图宣称当前已接通视频与 MP4。

## 5. 节点的实际 UI 解剖

### 5.1 文档节点

卡头为文稿名、已保存/草稿版本和章节数；正文区显示当前章节摘要与未决问题，底部主动作是“展开文稿”。输入端默认隐藏，展开可见原始想法、来源文档和受保护设定；输出端为版本化全文/选章/句段/已接受分镜方案。

描述编辑不能只有 200 像素 textarea。双击进入现有 ScriptEditor，保留来源视图、章节滚动和对话草稿。Agent 动作是讨论、起草、改指定章、拆镜、检查遗漏；纯讨论不生成替代全文。发出任务时冻结章节范围，不随用户随后点的人物节点改投。

“拆成六镜”先显示方案差异，接受才创建/更新 Shot 与人物场景关联。不是让模型每次返回一套新 UUID 覆盖已有镜头、已采用媒体和时间线。

### 5.2 人物与造型节点

主面板是身份基准图，下面是姓名/身份短描述、“造型 2 / 声音 1 / 用于 6 镜”。造型页签有服装、表情、姿势与来源版本，未提供内容显示未知。身份与服装不用一个大 prompt 文本覆盖。

输入分为文稿角色事实、已核对身份图、指定造型与本次例外；输出分为 CharacterFacts、IdentityImageRef、LookRef，不能只有“图片输出”。常用动作是编辑设定、生成造型候选、比较、采用、本镜使用、查看使用处；“换衣服”直接定位 costume 维度而非改角色名。

当前 CharacterLookDialog 是项目人物图浏览，不能标为完整资产包已交付。R1 可先做好现有设定/采用图/使用位置；专业三视图、资产包发布与更细保护按 R2 接入已有角色方法。

### 5.3 场景、站位与道具节点

场景卡主图下显示时间/天气/光源，空间页展示入口、路灯、门口相对位置；故事场次作为使用范围，不混入场地名字。站位图卡用自己的 pose anchor 标记“空间参考”，不能假装它是已解析的人体骨架。

道具卡重点是外形、持有人、携带/摆放状态和出现镜号。女孩举起的灯属于该镜动作与使用关系，不能因为灯卡被放在门口组里，就推断全部镜头出现灯。没有实际道具图片时输出只有 PropFacts，没有 ObjectImageRef。

当前锚点的上传、采用和固定引用入口直接复用 WorkspaceAnchors；新画布提供相同动作的就地版，并链接原版本编辑器。创建道具占位卡不会让生成步骤误认为已经有可发送媒体。

### 5.4 镜头节点

上方窄行显示 SB04、5 秒、场次与实际制作状态。中央画面使用采用版本；未采用新候选只在抽屉与角标出现。画面下面分别是“动作/镜头”“对白/声音”“引用 3”三个可展开区，画面描述与 notes 不再靠同一文本框猜模态。

输入槽按任务出现：剧本段落、角色事实、身份/造型图、场景图、站位、首帧、声音。输出是 ShotFacts、已采用画面引用、已采用视频引用与句段引用；不是把当前屏幕缩略图当唯一输出。

上述多模态面板不代表当前 Take 表已有多个 selected 槽。现阶段沿用单一主视觉采用，首帧以已确认的固定 ReferenceBinding 保留原图片 Take，视频在 Clip 或主视觉采用中有自己的明确引用，声音走句段采用/音轨使用。不得在前端临时复制 selected 标记来伪造画音分锁；未来独立视觉槽需另行实现正式采用契约。

主动作依据真实状态为生成画面、查看候选、生成视频、进入时间线；常用工具条只保留当前模态可执行动作。换到“台词”仍是同一 Shot 的音频制作表面，不因写了 notes 就把视频框永久变音频框。

### 5.5 对白与声线节点

句段显示说话人物、准确文本、语种、声线配置版本、试听、实际时长和字幕使用处。输入为 LineText+VoiceVersion，不把“机器人低沉声”文字描述冒充可用系统声线。上传音频参考也不等于已克隆声音。

三句对白各有身份和音频采用状态；更正一句只更新该句，其他两句、视频、镜头时长保持。R1 兼容 notes 和现有字幕采用流程；专业展开走现有 speech.initialize/voice.create/save/adopt，使用原真实声线目录。

当前 take.select 对同一 entity 只有一个 selected 槽，画面已采用时不能直接拿它采用声音，否则会清掉画面。音频句段采用应走 speech.adopt，现有短片兼容路径按 caption.ts 判断并写字幕，必须保持画面引用。

### 5.6 图片、视频与音频素材节点

图片显示真实像素、透明通道与来源，选区按原图坐标；视频显示可播放封面、源时长、入出点、帧定位；音频显示波形/时长、声道与播放。卡片的自然高宽比以内容为准，不把所有节点压成正方形图片。

输出端为固定 MediaRef；选一段视频后另输出 MediaRangeRef，取帧生成独立派生图。预览某候选不会切换当前采用版本。当前主 CanvasNode 与 auxiliary media 的呈现应合并到同一媒体视图组件，不丢掉辅助素材已有的播放能力。

### 5.7 组合与转换节点

Composition 主体是小型镜头条、声音轨摘要、整段播放与“展开时间线”；输入为有序 Clip/音频使用位置，不是任意图片集合。它保存编辑关系，不在节点 JSON 里再存一份时间线。导出文件另有固定输出身份。

Converter/工具处理卡必须显示“输入→具体转换→输出”，例如视频 2–4 秒取帧、图片裁切、音轨提取。中央用前后预览或参数，底部显示真实结果与来源。参数变化只创建待执行草稿，用户或合法计划提交才处理；没有转换能力时提供明确缺口，不改个文件扩展名冒充成功。

制作卡允许折叠成结果下方的一行；只有需要调流程才展开端口和链。它可配置输入和设置，但 queued/running/unknown/succeeded 来自原 Run，不可直接拖状态到“完成”。

每张卡分开显示四个轴：内容为未填写/草稿/已保存及 revision；输入为缺材料/可制作/来源变更/不支持；制作来自真实 queued/running/unknown/failed/终态；采用与使用为未采用/已采用/在片中若干处。四轴由现有事实计算，不能用一个绿点“完成”掩盖已经生成但未采用、采用但未入片或旧引用的问题。

### 5.8 集合与布局组

结果集合按 targetKey 展示每镜候选、失败和采用，不按完成先后排乱。参考集合提供角色槽与成员顺序；镜头序列提供明确播放顺序；视觉组只收纳空间布局。四者不能共用一个“组=批处理”开关。

分组尚未实现。先提供选区与临时聚焦，后续视觉组保存 child boardItem IDs、边界与折叠，不复制作品。折叠组不改变引用，不变成一个模糊 bitmap，也不暗中获得批量生成授权。

## 6. 端口设计：让用户连的是具体材料

端口默认仅在选中、悬停、拖线或展开制作时出现。名称用“角色设定”“采用画面”“首帧”“对白”等创作语言，点击可看本次来源。开发类型放高级信息，不常驻一排内部泛型。

| 输出类型 | 可接输入 | 必须检查/转换 |
|---|---|---|
| TextSlice/DocumentRevision | 文稿参考、剧情段落、TTS 文本 | 原文版本、Unicode 范围与引用；TTS 限字、确认读音，不自动读整本文稿 |
| EntityFacts/LookRef | 镜头设定、人物/场景条件 | 主体 ID、DetailPin、状态版本与局部例外；不能当成图片附件 |
| CandidateRef<Image> | 比较、固定版本派生、待审参考 | 必须明确“用此候选”或采用；不能从“最新生成”默认推断已批准 |
| AdoptedMediaRef<Image> | 身份图、场景图、普通参考、firstFrame | 角色支持、真实像素/MIME/大小、采用身份与版本策略；首帧不等于身份图 |
| MediaRef<Video/Audio> | 运动/声音参考、时间片段转换、剪辑 | 源版本、时长、支持模态；当前 gateway 不支持则拒绝，不降成一句文字 |
| MediaRangeRef | 取帧、切片、转录、Clip 源范围 | 明确 source timebase/start/end；时间线坐标先转换成源坐标 |
| RegionRef/MaskRef | 支持的裁切/局部重绘/区域工具 | 原媒体 hash/像素尺寸/坐标空间；普通 reference.mask 当前被拒，走局部编辑器 |
| OrderedCollection<T> | 有序组合 | 顺序与每项角色明确；不隐式 flatten，不自动拼图 |
| KeyedCollection<K,T> | 每镜/每 SKU 配对 | 稳定 targetKey，一对一缺项报错；不按数组索引错配 |
| ClipUseRef/TimelineRevision | 序列、混音、交付 | 使用位置、源入点/速率/轨道锁；不能代替 Shot 的采用选择 |

每个 PortSpec 还声明 direction、required、cardinality、duplicates、orderPolicy、acceptedRoles、geometry/time constraints、capability support 和 target scope。类型匹配只是第一关，几何/时间约束和模型实际支持再分别验证。

当前 Go ReferenceSpec 已支持 whole/region/time/text 形状，见 `domain/brief.go:72`；`data/brief_inputs.go:92` 要求图像/声音/运动的真实 MIME，mask 明确拒绝。schema 能保存 region/time 不代表供应商已经支持该控制。现有 H3 适配仅单张 firstFrame，image-01 仅 identity；Seedream 的 referenceAssetIds 是另一条最多三图路径，不能合并宣传成所有角色都可分开控制。

### 6.1 连接操作的明确语义

人物→镜头的“参与本镜”创建 character_in_shot；场地→镜头的“发生于”创建 location_in_shot。它们表达作品关系。若用户要真实出图参考，再创建/解析输入绑定；UI 同时显示“已关联人物”与“本次发送人物图”，不可用一根无标签实线混淆。

从 adopted image 拖到视频 firstFrame 槽，创建 ReferenceBinding(role=firstFrame)；从声音拖到对白槽，应选择“作为声音参考”还是“使用已制作句音频”，两者效果不同。拖到内容卡中央只打开合法角色菜单，不直接替换当前媒体。

从输出拖到空白，按类型列可用操作，选择“取帧”才创建处理草稿并预填源；拖到不兼容槽显示原因与可选转换，不自动调用付费分析。解除绑定只阻断未来使用，保留源素材、已派发输入和既有候选。

null、空列表、未知与明确无分别保存。必需首帧 null 阻断；无对白是合法空列表；“雨衣颜色未知”不能编成蓝色；手工静音是明确无音轨。required minCount 不满足时显示端口补料动作，不静默跳过对象。

叙事关系图允许合理环；制作 DAG 拒绝自环/间接环；版本化派生需指向已存在旧版本。反馈式再做一版要建立新修订，不能让节点输出回接自身“当前采用”后无限自动生成。集合循环、笛卡尔积与广播必须显式选择并列出展开数量。

## 7. 完整节点定义与绑定实例

下面是拟议的叙事镜头预设视图/设置 schema 实例，绑定共同样片第 4 镜；它要求故事来源，不代表自由图片/视频节点也必须先有剧本。`shot:S1..S6`、`role:robot/girl`、`scene:street/doorstep`、`line:L1..L3` 是跨稿统一的设计夹具符号，实际 API 要解析为真实 UUID。此例不直接作为 entity.properties 整包覆盖，也不是现有 HTTP 请求。NodeDefinition 属于 UI/能力注册，NodeInstance 只引用对象、端口和布局；端口值以 ReferenceBinding 和领域对象为真源。

```json
{
  "schemaVersion": 1,
  "definition": {
    "id": "orafo.narrative-shot-authoring", "version": "1.0.0",
    "presentation": "shot", "ownerKind": "creative-entity",
    "panels": ["adopted-picture", "motion", "dialogue", "references", "candidates", "production-source"],
    "settingsSchema": {
      "type": "object", "additionalProperties": false,
      "required": ["durationSeconds", "movement", "candidateCount"],
      "properties": {
        "durationSeconds": {"type": "integer", "minimum": 4, "maximum": 15},
        "movement": {"type": "string", "minLength": 1},
        "candidateCount": {"type": "integer", "minimum": 1, "maximum": 4}
      }
    },
    "inputPorts": [
      {"id": "story", "type": "TextSlice", "min": 1, "max": 1, "role": "story-source"},
      {"id": "characters", "type": "EntityFacts", "min": 1, "max": 2, "role": "cast"},
      {"id": "pictures", "type": "AdoptedMediaRef<Image>", "min": 0, "max": 3, "roles": ["identity", "scene"], "order": "explicit"},
      {"id": "firstFrame", "type": "AdoptedMediaRef<Image>", "min": 0, "max": 1, "role": "firstFrame"},
      {"id": "dialogue", "type": "LineRef", "min": 0, "max": 8, "order": "explicit"}
    ],
    "outputPorts": [
      {"id": "shot", "type": "ShotFacts", "cardinality": "one"},
      {"id": "picture", "type": "AdoptedMediaRef<Image>", "cardinality": "optional"},
      {"id": "video", "type": "AdoptedMediaRef<Video>", "cardinality": "optional"},
      {"id": "takes", "type": "KeyedCollection<TargetKey,CandidateRef>", "cardinality": "many"}
    ],
    "actions": ["edit-description", "discuss-shot", "make-picture", "compare-candidates", "prepare-video", "open-timeline"],
    "agentScope": {"target": "owner-entity", "include": ["story-slice", "bound-facts", "bound-media", "adjacent-shots"], "write": "proposal-only"}
  },
  "instance": {
    "boardItemId": "boardItem:S4",
    "entityId": "shot:S4", "entityRevision": 7,
    "title": "SB04 门口停步", "position": {"x": 1072, "y": 720},
    "settings": {"durationSeconds": 5, "movement": "固定宽景重建空间", "candidateCount": 1},
    "bindings": {
      "story": [{"owner": "doc:story", "section": "门口", "revision": 3}],
      "characters": [{"entityId": "role:robot", "revision": 4}, {"entityId": "role:girl", "revision": 6}],
      "pictures": [{"bindingId": "binding:S4:robot", "sourceRef": "role:robot", "revision": 1}, {"bindingId": "binding:S4:girl", "sourceRef": "role:girl", "revision": 1}, {"bindingId": "binding:S4:doorstep", "sourceRef": "scene:doorstep", "revision": 1}],
      "firstFrame": [],
      "dialogue": []
    },
    "view": {"activePanel": "motion", "expandedProcess": false},
    "readiness": {"picture": "ready", "video": "missing-first-frame", "adoption": "explicit"}
  }
}
```

readiness 是由当前资料和能力计算的投影，不允许客户端写 ready 绕过缺首帧。binding 中 story.section 仅是示意选择器，实际须用文稿 ID、版本与唯一范围解析，不能用“门口”标题代替身份。pictures 三项必须在读取绑定后核对两张人物 identity 与一张 scene；任何一项缺失都显示实际发送集。

下例是既有 `reference.bind` 命令形状的完整合成示例，用于将已采用首帧固定到该镜。所有 ID 都是合成数据，不声称本机存在这些素材；该命令只建绑定，不启动视频。

```json
{
  "commandId": "60000000-0000-4000-8000-000000000001", "type": "reference.bind", "schemaVersion": 1,
  "workspaceId": "70000000-0000-4000-8000-000000000001",
  "projectId": "70000000-0000-4000-8000-000000000002",
  "branchId": "70000000-0000-4000-8000-000000000003",
  "actor": {"kind": "user", "id": "70000000-0000-4000-8000-000000000004"},
  "scope": {"entityIds": ["20000000-0000-4000-8000-000000000004", "80000000-0000-4000-8000-000000000001"]},
  "expectedRevisions": {"80000000-0000-4000-8000-000000000001": 3},
  "payload": {
    "id": "90000000-0000-4000-8000-000000000001",
    "spec": {
      "sourceEntityId": "80000000-0000-4000-8000-000000000001",
      "targetEntityId": "20000000-0000-4000-8000-000000000004",
      "name": "SB04已核对首帧", "role": "firstFrame", "versionPolicy": "fixed",
      "takeId": "80000000-0000-4000-8000-000000000002", "sourceRevision": 3,
      "polarity": "include", "origin": "manual", "status": "confirmed",
      "explanation": "门廊宽景，机器人左、女孩中、家门右，保持雨衣和门口空间；本镜无对白。",
      "priority": 50, "range": {"kind": "whole"}
    }
  },
  "correlationId": "60000000-0000-4000-8000-000000000002"
}
```

提交走现有 `POST /projects/{id}/commands`，按真实对象 revision 与权限校验。制作时另由 runtime 解析 bindingId/expectedRevision 并冻结真实 Take/Asset；不允许只拷贝示例中的名字、URL 或自报尺寸。没有合法首帧、未通过当前停机项时仍不提交视频，也不单独发送 adaptive。

## 8. 六镜样片怎样落在节点上

| 镜头/场景 | 画面与表演目标 | 本次画面参考 | 声音/字幕与使用位置 |
|---|---|---|---|
| SB01 / shot:S1 0–5s 老街 | 宽景，女孩在左侧屋檐下，机器人从右侧短距离滑近停住、面向女孩；暴雨与停电空间建立 | robot identity + girl look + street adopted image | 女孩 line:L1“我找不到家了。”，计划0.9–3.1s；雨声待真实素材，Clip C01 指实际采用视频 |
| SB02 / shot:S2 5–10s 老街 | 机器人中近景，女孩在左侧前景；机器人转向屏右，头灯指向路面引路，无拟真人嘴动作 | 同三张固定参考 | 机器人 line:L2“跟着我。”，计划6.1–7.5s；以实际音频时长校正 |
| SB03 / shot:S3 10–15s 老街 | 同侧横移，机器人稍在前、女孩在后，从屏左向右过水洼，摄影机保持轴南侧 | 同三张固定参考；尾帧承接未接通时不得虚构 | 无对白；机器人没有携带门廊的红提手灯，未生成尾帧不能声称使用 |
| SB04 / shot:S4 15–20s 门口 | 宽景重建空间，机器人左、女孩中、家门右，二者停下，末尾机器人头灯变弱 | robot identity + girl look + doorstep adopted image | 无对白；雨在檐外、电机声停，不新增解释旁白 |
| SB05 / shot:S5 20–25s 门口 | 女孩左手提起门内挂着的红提手电池灯并点亮，照向左侧机器人 | 两人物+门口三图；灯来自核对过的场景资产及状态 | 女孩 line:L3“这次，我给你照亮。”，计划21.0–23.8s；画外或侧身承载，不假称口型已实现 |
| SB06 / shot:S6 25–30s 门口 | 双人中景，女孩右、机器人左，灯仍在女孩左手，暖光照亮机身和地面；停留收束 | robot identity + girl look + doorstep adopted image | 无对白、无音乐，雨声延续，硬切结束；声音与画面使用各有身份 |

这是内容方案，不是秒数已经验证。配音实际长于可用区间时，先给“缩台词/改语速/延长镜头并改总长”的选择，不能裁掉半句或把三秒音频硬标两秒。新增旁白会改变用户要求，不能由声音节点默认补上。

与 09 统一的造型为白色圆角机身/蓝侧板/灰货箱机器人、黄雨衣/黑短发/黑雨靴女孩；本稿 L1/L2/L3 对应 09 的 g1/r1/g2。灯最初熄灭并挂在门内，S5 首帧仍是伸手准备拿灯，视频中才取下点亮，S6 延续左手持灯状态。需要独立精确道具参考时重新选择三槽或明确分阶段制作，不假称发送第四张图。

每镜的图片制作包明确镜号、当前原稿片段、人物/场景 IDs、三张真实参考的有序 Asset/Take、动作、景别、位置、光线、禁止变更与输出规格。二维手绘只是一项风格，不能代替机器人外形、女孩雨衣和门口布局的固定资产。

每镜的视频包另含已采用首帧、动作起止、机位运动、5 秒目标和声音策略。没有首帧不发；首帧图采用不代表视频已采用；视频采用不代表已进入 C04；C04 替换不代表其他使用同一 Shot 的片段都换版。

## 9. 十四个必须完整落地的用户操作

### 9.1 点选与切换表面

单击 SB04 只改变编辑选择，显示其 NodePrompt 与工具条；播放高亮仍跟随真实 Clip。双击进入视频/镜头聚焦编辑器，退出恢复同一视口和输入草稿。当前 workbench 的选择、浮窗与 NodePrompt 避让可复用，后续把 WorkContext 明确分成 entity、boardItem、usage 与局部选区。

切换工作流/故事板只改投影。故事板仍是宽创作对话+分类素材，不变成六格墙。不得调用 arrangePipeline；当前位置继续由 BoardItem 保存，视口/对话开关/当前对象按项目个人状态恢复。

### 9.2 修改镜头描述与讨论

在 SB04 输入“女孩回头更慢一点”，讨论先给提案与前后差异。采用文字提案后才 `entity.update` content，保留 properties 原字段；镜头时长/运镜分别更新 durationSeconds/movement，不把尺寸/秒数重复写进标题。纯讨论不改稿，不调用媒体。

当前 canvas-assistant 的原上下文 fingerprint 与明确采用继续保留。将来 typed ShotView 只投影该镜、前后相邻镜、关联设定与明确参考；不能把整张画布含其它作品的所有数据喂给助手。

### 9.3 拖线关联与 @引用

robot→SB04 的“参与本镜”落 `relation.create{type:character_in_shot}`；对应场景用 location_in_shot。`@机器人` 接受建议后选择“角色设定”或“身份画面”，统一走同一个 binding 编辑器。当前“按引用填写”只是把参考摘要/图片编号写进描述，不得标为已经建立 typed binding。

重名时显示所属角色/造型/场景路径；重命名只改 title，引用 ID 保持。发送前的“实际输入”列两个人物图与场景图，序号由这次发送顺序生成，不用字符串“图片1”充当持久身份。

### 9.4 断开与来源丢失

删除人物参与线走 relation.delete；解除身份媒体绑定走 reference.delete，两者分开说明影响。断开后下一次输入重编译，已发请求仍固定原引用。源被删除/撤权时标来源不可用并阻断依赖步骤，不能从浏览器旧缩略图继续偷发。

### 9.5 看候选、采用与清除

点候选只打开 CandidatePreview，采用才 take.select；需要 entity 与候选当前 revisions。清除当前采用走 take.clear，候选/原文件保留。当前 `mapping.ts:197` 图片候选逻辑需推广为按 MIME 分槽的视图；在后端采用语义未细化前，不能伪造多模态同时 selected。

新结果基于旧描述时显示“基于旧版”，用户仍可比较但不自动覆盖。查看候选、采用、写入时间线是三次不同操作，主动作按当前状态明确表达。

### 9.6 批量六镜制作与批审

多选 SB01–SB06，显示每镜绑定的角色/场景、每镜候选数与缺件。一次六张图片按 Q7 先数量确认；任何视频同样确认，不把六张拆成两个三张批次规避确认。没参考的镜头列为受阻，其余镜头可按明确选择继续。

结果以 shotId/targetKey 放回原候选区；SB03 失败只重试那一项的明确已失败操作。unknown 只核对原运行，不批量重发。批审支持逐镜采用与“只采用选中的四镜”，不把全部勾选默认为更换时间线使用。

### 9.7 把 SB04 放进时间线与只换 C04

从视频候选选择“放入片段 C04”，进入现有 clip.create/update 或 clip.replaceTake 的合法路径；已有媒体片段换 Take 必须提供源时间映射并核对该 Clip revision。不能调用 take.select 来代替局部片段替换。

若同一 Shot 在回忆镜头还有 C12，只改 C04 不动 C12。没有可用源时间映射时显示冲突，不自行编一个入点；原有剪辑、速率、音量与字幕不因节点换缩略图被重排。

### 9.8 改对白与字幕

在 line:L3 改一句，当前兼容路径更新 SB05.notes、生成 speech 候选、再按原 caption.upsert/音频采用保护落地；专业句段路径用 speech.save 与 speech.adopt。字幕 Caption 有独立文字/起止时间，允许校正，不把所有画面 take 的 selected 清掉。

人物说话身份来自 line:L3.characterRef→voiceRole/version，不能仅按声音文件名猜。若女孩换声音，只重做她相关句段并核对音画长度，机器人句与六镜图像保持。

### 9.9 删除摆放与删除作品

菜单明确区分“从此画布移除”“删除作品对象”“删除素材原件”。移除只 board.item.delete；作品仍能从分类素材/使用处找到。删除 entity 遇 takes/clips/relations/锁定/审核引用时保持 Go 的 resource_in_use，先给实际影响清单，不级联删除影片。

当前 diff.ts 会在对象被使用或有关系时改删 BoardItem，并删主关系；新 UI 应提前解释真实行为，不能让按钮写“删除对象”却只是从画布消失。独立解除引用与移除摆放也不应总是捆绑。

### 9.10 复制节点与同物再摆一次

“复制为新作品”分配新 entity ID，复制文本/允许设置，不复制 selected Take、运行 ID、未采用提案与旧目标引用；图片可作为显式源参考后续使用。当前 duplicateNodes 已清图片/takeId，但仍拷消息，迁移时需明确复制对话是否勾选，默认不携带可执行提案。

“在这里再显示同一人物”仅创建另一个 BoardItem，entityId 相同；编辑一处设定两处都更新，布局各自独立。mapping 不能再用 entityId→单个 placement 覆盖另一处。两项操作的菜单与结果必须明显不同。

### 9.11 分组与整理

框选后临时聚焦可先用现有能力；“成组”当前没有，需新增纯布局 group 操作与持久布局映射，拟议命令为 board.group.create/update/disband，进入正式注册与 CAS 之前不能调用。拖组只用 board.move 移动子 BoardItem，展开/折叠不改镜头顺序、不加参考、不提交生成。手工“整理”才运行 arrangePipeline 并显示一次可撤销布局变化，切视图绝不自动整理。

### 9.12 撤销与多版本

文字、关系、摆放、采用可撤销的操作以原 command receipt 为依据，走 command.undo 或专用领域撤回；冲突时保留后续人工修改。现有本地 Project 快照撤销迁移为清楚区分未保存草稿撤销与服务器条件撤销，不能把撤销“生成”解释为返还已用次数或删除供应商作品。

“用相同输入再做”固定历史 Take/引用/参数创建新候选；“按最新设定制作”重新解析并显示变化。历史版本卡不会跟随新采用值移动，恢复旧版也不覆盖已经固定的交付版本。

### 9.13 上传、裁切与转换

拖图片到空白创建图片/参考对象与候选，上传到人物卡则归到该人物候选，明确落点。裁切先开局部编辑器，保存 RegionRef/派生图；蒙版只绑定确切原图，不用通用 reference.mask 冒充局部重绘。

当前“高清、去字幕、主体消除”部分入口只追加要求，逐帧拉片/剪取跳时间线；新工具条按实际能力分成真实处理、编辑建议与尚不可用。只有后端真的执行对应工具才显示转换步骤与产物，不把提示词追加写成已经处理成功。

### 9.14 从对话或进度定位

总控回复“第4镜待审”必须引用真实 shotId、takeId 或 Run ID，点击定位并打开对应候选，而不是搜索标题。任务折叠显示“6镜，4完成、1待审、1受阻”，展开可定位每个 targetKey；对象移动不改变结果落点，删除后迟到结果进入可核对未归位候选，不复活新卡。

## 10. 只改女孩雨衣，怎样保护已经做好的片子

修改请求先区分“只改 SB04 这一镜”“门口场景的 SB04–06”“所有六镜及以后都改”。默认按用户明确范围；不清楚的影响范围才问一次，不能把局部衣服要求升级为全角色永久身份修改。

永久造型更正写 Character 的 costume 新版本并确认，保留 identity、机器人与声线；本镜例外写该镜固定 DetailPin/override，不另建同名女孩。当前 entityDetails 已有版本/确认/撤回和 binding-preview，可复用其实际命令：entityDetails.save/confirm/withdraw/bindings.apply。

影响分为四层。事实层找实际引用该 costume 的镜头；媒体层比较新旧实际输入，把 SB04–06 标“采用图基于旧造型”；制作层仅失效还未派发且消费该输入的步骤；剪辑层列 C04–06 与任何重复使用处，保持原视频可播放，等待逐处替换决定。

如果 SB06 手工锁定原画，它仍显示“已锁定旧版”，不自动更新也不伪装一致。用户可保留局部例外、解除保护后重做或撤回造型更新。纯节点改名、移动、折叠不使媒体过期；动作/空间/参考变化才按实际输入影响相应产物。

局部重绘只有当前模型/蒙版能力可支持时推荐，能否严格保脸/背景按实测能力说明；无可靠区域修改能力时提供整图/整镜新候选与待人审，不能因为输入写了“只改雨衣”就承诺像素不变。

未发图片重新编译后按原授权范围决定是否新提交；已经 SendCommit 的视频继续按原票据核对，旧结果隔离为旧输入候选，不换 ID 自动重拍。对白/音乐若没有消费造型输入不重做。费用分成新图片、受影响视频、可复用音频、人工复核，未知费用保持未知，当前积分未接通不伪造扣分。

## 11. 与现有命令和文件的实施切片

| 切片 | 具体修改位置 | 可验收产物与当前缺口 |
|---|---|---|
| A 节点视图适配 | `web/lib/studio.ts`、`mapping.ts`、`types.ts`、`auxiliary-canvas.ts` | 分开 ObjectRef/NodeInstanceRef，主/辅助节点同选择与视口；同物两次摆放不丢；不改现有 entity 身份 |
| B 不同节点解剖 | `canvas-node.tsx`、`auxiliary-canvas.tsx`、`script-document-card.tsx`、`character-look.tsx` | Document/Character/Scene/Shot/Image/Video/Audio 实际呈现；图片不吞视频；候选/采用/在片中三态独立 |
| C 作用范围与编辑 | `workbench.tsx`、`node-prompt.tsx`、`workspace-assistant.tsx`、`workspace-sessions.ts` | 点选/播放/Agent scope 分开，切表面保草稿；章节与本地编辑器原保护保持 |
| D 引用编辑器 | `reference-bindings.ts`、`workspace-anchors.ts`、`workspace-anchors.tsx`、`node-studio.ts` | 拖线/@/槽位复用一份绑定，区分 relation 与 reference；实际发送内容可查，不再靠字符串编号 |
| E 持久命令与撤销 | `diff.ts`、`projects.ts`、Go `commands.go`/`brief_inputs.go` | 精确映射 board.move/item、entity、relation、reference、take；当前单placement与关系key需保守迁移，未知写不重发 |
| F 图片/声音制作 | `production.ts`、`runtime.ts`、`caption.ts`、`voice-profiles.ts`、Go harness | 三图实际发送清单、目标冻结、候选逐镜归位、声音不清画面；首帧/视频仍遵守原停机项 |
| G 使用位置与组合 | `timeline.ts`、`film-timeline.tsx`、Go clip/source-map 命令 | Clip 只替换指定使用处；进入时间线不按新shot顺序自动重排；真正MP4另按R1链路补齐 |
| H 展开制作过程 | 复用 ProductionTask/Run/Step 投影，加轻量过程布局 | 内容来源、依赖、结果准确互跳；当前无通用制作卡/ports页面，先做本例固定链，不要求R6作者平台先完成 |
| I 造型与专业扩展 | `domain/entity_details.go`、`data/entity_details.go`、角色/系列/漫画方法 | R2角色包、R4漫画页格、R5系列正史逐项接入；不将漫剧镜头默认改成静态漫画页格 |

A–G 以现有创作入口逐个合并，不先重写全站状态模型。新的 node registry 只是呈现、端口与动作投影，业务 schema 与准入仍复用 07 的能力契约，不把所有节点配置散放 properties 再由散文执行。

BoardItem 目前只指 entity，过程节点不能塞一个假 Shot 来满足外键。首版过程布局可用受限个人视图记录；需要共享持久化时再扩展“可摆放引用”的受控 union，分别引用 entity/固定Take/planStep/timeline，迁移保留旧 BoardItem ID 和位置，不复制领域正文或运行状态。

## 12. 验收必须看到的作品与操作结果

固定样片先生成/导入隔离资产夹具验证身份链，再在已接通能力上做一次经数量确认的代表链。mock 可以证明三个参考实际送入、候选归位和局部替换，不能证明人物视觉一致、声音表演好或真实视频已出片。

1. 一句话方案接受后，两个角色、两个场景、六镜与三句对白都有稳定身份；刷新后仍能逐项定位，不被旧项目示例内容填满。
2. 工作流/故事板来回切换，原 BoardItem 坐标、选中/输入草稿与候选状态保持；未触发整理、模型或作品写入。
3. 同一人物两个摆放实例共享设定，各自位置独立；复制新人物则有新 ID 且不继承已采用媒体/运行身份。
4. SB04 实际发送最多三张有效参考，日志/缩略图/Provider输入一致；灯没有第四张假引用，缺参考能定位端口。
5. 采用图片、采用视频、替换 C04 都有独立回执；另一个 C12 与声音不变；尝试用错误时基映射被拒绝。
6. 改 line:L3 后只出现这一句的新候选与字幕待核对，机器人句、画面采用和另外两句保持；音频超长不被静默裁掉。
7. 蓝雨衣修改只影响明确范围；手工锁定 SB06 保留原版并显示例外；旧输入在途结果可查但不自动采用或重发。
8. 从对话/进度/候选/时间线四个入口都能定位同一 shot/take/useSite；对象被移动仍归位，对象被删除不复活。
9. 有使用处的对象删除先说明影响，画布移除不删文件；解除引用与移除卡片是分开的用户动作。
10. 一镜失败只补该镜，unknown 只核对原 ID；图数/视频确认仍符合 Q7；没有真实文件时不显示成片交付完成。

这十项共同定义节点系统对 ORAFO 的价值。后续视觉样式应围绕这些真实内容与动作评审，不以新增多少节点类型、端口数量或后端资源卡片衡量完成度。
