# 叙事扩展操作合同：范围与准入

2026-10-21，规范需求号R-1021-13。原本地设计提交使用R-1021-11，但该号与远程其他需求碰撞，过渡编号R-1021-12又被并行工具用于情绪创作系统，规范号由主代理集中归一为R-1021-13；本文件不重写Git历史。`story-operations.schema.json`的`$id`保留`r11`路径作为稳定合同身份，不表示继续占用旧需求编号。

本批把[叙事与时序开发规格](../03-叙事与时序开发规格.md)中已有的8个请求示例登记为严格JSON Schema草案。它们仍是拟议operation，不是已挂载API、运行工具或费用权限。扩展合同不改变公共13类操作、旧三角色、漫画文字、商品背景、短剧二岗的现有白名单。

## 1. 文件和验证结果

| 文件 | 内容 | 能证明什么 |
| --- | --- | --- |
| [story-operations.schema.json](story-operations.schema.json) | 自包含Draft 2020-12，8个operation判别、公共信封和各自闭合payload | 字段、基础类型、必填、枚举和条件分支符合本批语法 |
| [story-cases.json](story-cases.json) | 76个合成请求，其中13正例、63反例 | 这些已登记案例的结构检查结果符合预期 |

所有对象都禁止额外字段；Ref由实际kind判别；服务端身份、执行成功、批准和检查通过不能由客户端塞入。`changes.value`不是任意JSON，而是由path判别的封闭结构。所有`$ref`均为本文件内的`#/$defs`，解析不访问网络。

本轮用隔离目录里的jsonschema 4.26.0执行`Draft202012Validator.check_schema`和全部76个案例，无失败。该结果不包括真实引用、权限、CAS、数据库事务、工具读取、费用、供应商结果、真实媒体或用户认可。

容量、文本长度及数组上限是本批建议的传输合同上限，实际profile、原脚本大小、像素资源限制及供应商能力中的更窄约束优先。不能把某字段可通过Schema理解为可以执行其全部最大值。

## 2. 已登记操作及其明确边界

| operation | 必需输入与判别 | 本批明确不接受的内容 |
| --- | --- | --- |
| `narrative.script.patch.preview` | script Ref；1–100项replace，每项script-block Ref、newText、reason | 任意正文对象；insert-after/delete尚未闭合锚点和块型，不在本批注册 |
| `visual.constraints.check` | shot-plan/panel目标、visual-bible Ref、typed constraints | 未登记property、任意value对象、客户端verification/reviewed状态 |
| `comic.timed-panel.patch.preview` | panel/clock/styleLock Ref、动态route、时长、分层、运动键与对白绑定 | 把comic-page当动态段；不带rig/pose的limited-animation；额外“已完成”字段 |
| `shot.plan.patch.preview` | shot-plan Ref、changes、reason；value由path决定 | 任意JSON补丁、自由camera字段、未登记状态后缀或订单/费用字段 |
| `previs.render.prepare` | spatial-previs/shot/clock Ref、范围、renderer/fps/size/passes、exportOptions | 零时基/零帧率、假pass、GLB不附manifest的请求 |
| `video.edit.preview` | shot-plan Ref、editRoute、change、preserve、referenceBindings、时长策略；路由决定其他输入 | 凭editRange猜retake；extend不指定端点/长度；generate-shot混入源视频或handles |
| `audio.caption.apply.preview` | cue/audio MediaPin、源样本范围、usage、节目入点、原文/说话者、alignment和allowClipped | 浮点tick、零采样率、prop充当说话者、客户端自报检查通过 |
| `timeline.ripple.preview` | timeline/usage Ref、新时长、ripple、显式联动ID、字幕策略和reason | 用本操作执行gap/overwrite、重复联动ID、forceUnlock或其他绕锁标记 |

这些操作返回提案或准备对象，不自动采用、不直接覆盖原件、不派发未批准的模型任务。`previs.render.prepare`即使是本地渲染，也必须通过实际已注册工人与资源准入；列在passes中的depth/pose必须再查实现状态，未实现时不可用。

## 3. 封闭的判别结构

### 3.1 镜头补丁

本批`shot.plan.patch.preview.changes`只接受四种path形状：

1. `events/<eventId>`：value为grip/release/contact/hold事件，含actorRefs、prop Ref、localRange和postconditions；可带preconditions/orderAfter。
2. `events/<eventId>/orderAfter`：value为唯一eventId数组。
3. `purpose`：value为有界文字。
4. `entryState`或`exitState`：value为受限StateMap。

StateMap只允许合法对象ID加`.owner`、`.rightGrip`、`.leftGrip`、`.visible`、`.known`或`.position3`后缀，分别绑定ID/枚举、布尔或三维坐标类型；没有`additionalProperties:true`兜底。actor ID是否真的存在、有权、是本场人物，owner是否与prop匹配，以及事件orderAfter无环，都由服务端读取真实对象再验。

move/gaze/speech/reveal等事件及完整camera更新还需独立typed schema。本批没有给它们放任意value入口，也不把不支持字段静默丢弃。要开放时须登记新分支/版本并补案例。

### 3.2 视觉约束

本批只登记`camera.translation`（明确移动枚举）、`camera.focalLengthMm`（正数）和`frame.subjectScale`（0–1的min/max对象）。同一目标/属性在重叠区间有不相容hard约束时应由领域检查返回冲突；两个请求各自结构合法不等于组合可执行。minFraction≤maxFraction也不是Schema能跨字段证明的事实。

### 3.3 动态画格

`route`只含motion-comic/limited-animation/full-animation；静态comic-page另走原Page操作。limited-animation结构上强制rigBinding和poseTrack，是否还必须visemeTrack由真实对白/可见嘴型和能力规则决定。full-animation可保存计划结构，不因这个枚举存在而获得视频生成能力。

styleLockRef在本批强制，不再从首张图猜画风。层sourceMedia/maskPin都固定take/asset/sha256；运动键本身有layerId、tick、position2、正scale2、rotationDeg和[0,1]opacity。层ID必须存在、同层同tick不得重复、tick不越duration，以及运动中段露洞仍需领域/预演检查。

## 4. 时间和路线规则

本文件的范围统一为域`TickRange={startTick,endTick,timebase}`。它和核心13类合同中的`Range={start,end,timebase}`不是可混键对象，adapter必须显式转字段并核时基。integer只是基础形状，所有实际区间仍须满足0≤start<end，并匹配对应源、时钟和采样语义。

### 4.1 视频四路线

| editRoute | 结构准入 | 领域必须再查 |
| --- | --- | --- |
| generate-shot | 禁止sourceMedia/sourceRange/editRange/handles/extension；从已存shot和typed参考编译 | 当前profile、首帧/人物/场景门禁、实际引用与批准范围 |
| retake | sourceMedia/sourceRange/handles/editRange必填；禁止extension | editRange包含于源；保护区/真实余量、返回有效段及exact策略 |
| extend | sourceMedia/sourceRange/handles及extension必填；禁止editRange | 指定端点是否可延伸、源PTS/状态、前后续接、增加时长与费用 |
| restyle | sourceMedia/sourceRange/handles必填；禁止editRange/extension | 运动/身份/商品等保留约束、风格参考、声音处理策略 |

`extension={side:start|end,durationTick>0,timebase>0}`是显式延长意图。向前延伸的正例仅证明结构可表达；具体模型不支持start时必须返回能力不可用，不能自动换成end。新入/出状态和总长由领域计划产生，不由此请求自报“已实现”。

referenceBindings显式存在，可为空。每项为role+sourceRef+sourceMedia，身份、场景、动作、首帧、末帧等作用分开；空数组不代表跳过Film原首帧/参考门禁。实际角色数量与组合以具体能力档为准。

### 4.2 必须保留的跨字段/真实状态检查

| 检查 | 输入/真实依据 | 失败动作 |
| --- | --- | --- |
| 区间有序与包含关系 | 每个TickRange、真实源时长/PTS | INVALID_INTERVAL或SOURCE_RANGE_EXCEEDED，不派发 |
| 时基和可表示性 | 源timebase、计划clock、帧率、音频sampleRate、已实现adapter | TIMEBASE_ADAPTER_REQUIRED/TIME_UNREPRESENTABLE，不能直接改旧1000接口 |
| 编辑上下文 | editRange±handles、真实可取源 | 明确裁短提案或拒绝；不能复制帧假造余量 |
| 音频对齐 | audio digest、实际样本数、usage/sourceMap、字幕原文 | 核词/句是否被trim，不能凭alignment证明原声正确 |
| Ripple影响闭包 | 当前revision、锁轨、联动关系、后续usage/cue/caption | 完整预览/同tx写入；锁轨或并发变化拒绝，不只移动主画面 |
| 角色/道具状态 | 原文与场景对象、事件pre/post、实际完整片段 | 计划检查和真实观察分开，不能以schema通过证明递物成立 |
| 费用/unknown | 原prepared/报价/Run/Meter/外部票据 | 只查原任务或重新准备获准范围，禁止借preview新发收费任务 |

## 5. 与前版例子的对齐更正

本批生成正例时显式补了两个原稿缺项，由主代理同步正文：

- timed-panel请求增加styleLockRef及对应expectedRevisions，满足原字段表的漫剧画风锁必填规则。
- video.edit请求增加payload.editRoute=retake和显式referenceBindings=[]，顶层operation只表示命令名称，避免把两种operation混成一字段。

extend另增加extension的端点/时长/时基定义，generate-shot和retake的互斥字段也落入Schema。retake的源[1.92,2.32)秒、每端0.32秒余量及源/节目映射仍沿统一递杯夹具，不在这里伪造实际采样或回执。

这些修改是合同补齐，不表示既有运行代码已接受新载荷。原稿中的其他扩展命令、响应示例与全量领域对象也不能被本文件的8个请求覆盖声明替代。

## 6. 尚未登记的操作

- M05的patch.apply、extract.preview、coverage.read，以及insert-after/delete的块型、锚点、逆操作仍需专属合同。
- M06的规范写入/局部例外/技巧检索，其他视觉property的typed value尚未登记。
- M11的Page编辑、路线转换、timed-panel apply、预演执行和复杂rig/pose/viseme内容尚未由本文件验证。
- M12的完整camera、移动/视线/对白事件、覆盖/连续性检查与计划采用仍需登记；本批只覆盖列明的补丁子集。
- M13场景实体/路径编辑、实际渲染/GLB回开结果，不能由一个prepare请求证明。
- M16真实prepare/confirm复用核心门禁；replacement preview/apply及复杂sourceMap需独立合同，不让候选采用自动替换clip。
- M17的SpeechDocument写入、TTS/ASR/混音/本地化执行与实际检查不在本批请求Schema内。
- M18的gap/overwrite/trim/split/grade/实际渲染要映射原命令或登记新合同，不能用ripple.preview执行其他编辑。

本批没有通过“任意JSON”掩盖这些空白。未登记操作应保持unavailable或只读草稿，不得为了显示完整功能列表而直接暴露模型工具。
