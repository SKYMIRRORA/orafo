# 漫画权威对象与兼容边界合同草案 v2

状态：Root 已批准第一切片实现方向；v2 按 Root 要求允许同 Panel 同页多次使用。本文不是实现完成或方法注册证据。上层需求以 `../comic-visual-story-20261006-v1.md` 为准；本稿不缩减气泡、拟声字、局部返工、源包与格转动画要求。迁移 070 仍只是预留。

## 1. 已有能力与必须补齐的真实缺口

审查父为已封 1382 后端（manifest `9c384557…b617`）及 FE57（manifest `33a3c2ff…a629`）。逐文件 SHA、代码位置和需求映射见 `../../evidence/comic-visual-story-20261006-v1/baseline-audit-v1.json`。后续实施应从 Root 指定最终联合父派生，不把本次基线覆盖到 A069/C068 上。

- `panel` 已是合法 Entity；目前仅 width/height/background/elements/durationSeconds 等普通属性。没有页格读序、气泡、角色锚或专业漫画页表。
- 现有 DesignDocument 在实现中由 `Entity(type=design|panel).properties` 承载；不能再建方法表保存另一份当前图层数组。
- 文字编辑已有 `TextRevisionTarget(kind=design-layer, resourceId=entityId, partId=layerId)`。正文仍是 text 图层的 text；无需复制到漫画 Dialogue 表。本路径当前使用所属 Entity revision，ContentRevision 固定为 0，不能伪称已有逐文字层修订。
- `ValidateProperties/validateLayer`、FE 的 `artboard()`、Canvas renderer 都只支持 image/text/rect。特别是旧 FE `artboard()` 会丢弃未知 type，直接让新版文档进入旧编辑器会在保存时损失气泡。
- 现有 Archive 有真实 ZIP、资产校验、原 ImportProject、新身份和事务保存，但新 panel/placement/anchor 引用不在 remap 白名单；只把 JSON 塞进 properties 不能保证正确重开。
- 图片时间化已具备 ClipVisual、ClipPictureMotion 及 RenderPlanV5 的真实两端线性位移/缩放、保持窗口和全局采样。不能把此描述成已有任意图层关键帧、推断深度或气泡运动引擎。

## 2. 唯一权威对象

建议在原实体 properties 添加**显式、可省略的版本化 comic 扩展**。旧 nil 扩展、旧三类层、旧方法/renderer/hash 完全保持。

| 内容 | 唯一可编辑权威 | 稳定身份与区别 |
|---|---|---|
| 一本/一条作品规格与页序 | 原 `sequence` Entity，`properties.comic={schemaVersion:1,role:book,...}` | `bookEntityId`；pageOrder 是 Page Entity ID 数组，不是时间线 |
| 单页/长条画板 | 原 `design` Entity，comic.role=page | `pageEntityId`；width/height 为页面像素规格 |
| 一格叙事与图文 | 原 `panel` Entity，comic.role=panel | `panelEntityId`；与 Shot 可选关联，不强制每格创建 Shot |
| 页面上的使用位置 | Page.elements 中新 `panel` 组件 | `placementId=layerId`；引用 sourceEntityId=Panel，矩形/裁切独立 |
| 页内阅读序 | Page.comic.readingOrder 的 placementId 有序集合 | 与 elements 绘制层序、Panel/Shot 身份及时间化时长分别保存 |
| 对白/旁白/拟声正文 | 原 text 元素 | ownerEntityId+layerId；TextRevision 原目标格式 |
| 气泡轮廓与尾线 | 新 `balloon` 元素，引用 textLayerIds | 不再保存一份正文，顺序明确 |
| 人物位置 | Panel.comic.anchors | anchorId +实际人物身份+所依附图层/固定图源 |
| 动态使用 | 原 Clip/TimelineRevision | 一个 Panel 可生成多个 usageId；不回写 pageOrder/readingOrder |

Book 只保存规格、pageOrder 和版式选择，不再包含 Page/Panel 正文副本。方法 invocation 仅保存固定输入、预算、操作记录及引用 ID；读取作品从上述原对象解析。RenderPlan 和包内固定 snapshot 是不可变派生证据，不是另一个可编辑 head。

同一 Panel 可以在同一页或不同页出现多个独立 placement。每个 placement 有独立 ID，readingOrder 按 placement；不得为重用强造新 Panel。编辑共享 Panel 前列出所有实际受影响 placements；仅改某次位置的裁切不改源 Panel。

## 3. 建议严格模型

下列为待冻结字段方向，不是已经存在的 API。

### 3.1 ComicBookV1 / ComicPageV1

Book: schemaVersion/role/format(page|scroll)/pageOrder/readingDirection(ltr|rtl|vertical)/minimumFontPx/bleedPx/safeInsetPx。长度/像素/页数硬上限在纯模型阶段明确，不能仅靠 UI。

Page: schemaVersion/role/bookEntityId/readingOrder/partRevisions。placement 使用既有几何 x/y/width/height/opacity/rotation，并新增 sourceEntityId、sourceCrop（Panel 本地像素矩形）、clipToFrame、border 的严格字段。首版旋转=0；不以 stretch 偷改比例，contain 或明确 crop 的映射和空白实际预览。

Page 的绘制顺序使用 elements 数组；readingOrder 必须与非空 placements 一一对应且无重复。明确空格为无源占位组件，有稳定 ID、可见空格语义；不伪造 Panel/素材。跨页移动是同一命令更新两页的 placement 与阅读序，不改变 Panel ID。每次跨页/重排完整 preview 展示旧新页序、位置和受影响依赖。

### 3.2 ComicPanelV1、图源与人物锚

Panel 保留原 elements；comic 扩展只保存叙事作用、typed 视觉动作、可选 Shot/ScriptBlock 引用、角色固定设定引用、anchors 和 partRevisions。图像仍是 image 层及原 Asset/Take；固定 sourceTakeId/sourceAssetId/sourceSHA/解码尺寸构成真实图源依据，不信任客户端 URL 或说明文字。

Anchor: id、speakerEntityId、固定身份 version/hash、imageLayerId、固定 sourceTakeId/sourceAssetId/sourceSHA、sourcePixel{x,y}。像素坐标属于已解码并校正方向的图源空间，不属于页坐标。

- 移动一个独立角色 image 层时，显示锚由该层变换推导；几何依赖变了则相关尾线/遮挡检查失效。
- 换底图只保留 speaker 身份和旧坐标证据，派生 effectiveState=needs_alignment；不能将旧点视为新人物位置。
- 一张扁平图中的角色没有独立图层时，不能声称可单独拖动人物。只能移动锚、明确局部编辑或采用新底图。
- 校准必须明确当前图源和具体 anchor，新审核绑定新图源；旧审核原件保留。

### 3.3 可编辑气泡、文字与拟声字

保持 text.type 不变，新增 comicRole=dialogue|narration|sound-effect 的 opt-in 元信息。文字仍走原 design-layer TextRevision；无独立复制正文。一个连续气泡可引用同 owner 的多个 textLayerIds，按显式数组次序，单个说话者。

balloon: 独立 id/几何/opacity/rotation，body=ellipse|rounded-rect|bounded-polygon，fill/stroke/strokeWidth，textLayerIds，tail（可省略）。tail 只接受固定数量有界控制点的 line/quadratic/cubic 结构与 anchorId 或 explicit endpoint；禁止任意 SVG path、HTML、URL、脚本或隐藏外部字体。旁白无尾线合法，人物不在画面中可明确无锚，不能自动推断说话者。

拟声字仍为可编辑 text，以同样字体/字距/描边等受控样式绘制；复杂弯曲/字形形变只有实现了对应版本化样式才开放，不把渲染 PNG 叫可编辑文字。motionIntent 与实际声音/朗读选择分开，不自动 TTS。

## 4. 命令、修订与局部撤销

复用原 Command、commandTx、ChangeSet、edit lease 与完整回执；新增闭合 comic 命令/profile，由服务器编译，不接任意 JSON Patch 能力。建议首批动作：book/page/panel create，placement move/reorder/crop，text edit，balloon edit，anchor align，panel image adopt，review confirm，timeline preview/apply，package publish。

Preview 使用 rollback-only 原事务计算完整 Changes 和 readResources，不登记媒介任务。Apply 在相同锁序重新解析源、重编 digest，严格期望修订与来源集合；有变化就阻断。身份固定 actor/workspace/project/branch/messageId；canonical 使用原 Go marshal 字节存 TEXT，hash 与完整请求、结果/修订、Changes 一并可查。临时权限/lease/数据库错误不形成永久内容拒绝。未知先 GET 同 ID；原权威 not_found 也只允许用户显式同 ID 同内容重试。

需要服务器维护 `partRevisions`（layer/placement/anchor/readingOrder），每项语义改变单调加一。客户端不签发修订。通用 entity.update、TextRevision、take.select 等所有可触及 comic 的既有入口都必须走同一 helper 校验与失效逻辑，不能只修专用工作台。对 legacy 无 comic 的实体不改变旧行为。

局部撤销从原完整 ChangeSet 推导本次修改的具体 component/path，核对原 actor/scope/command 与该部件 after 值和 part revision，重算反向 preview。只替换原改动路径，保留其它层/格的新内容；同部件 A→B→A 仍因修订变化冲突。对关联审核/锚的派生变化列全组，不静默恢复过期“已通过”。删除新建对象前检查现有 page/Shot/clip/方法来源/包引用，不绕已有 created-object undo fence。

这需要专用 undo 编译器。当前 G04 的整设计严格回滚 guard 只能拒绝后续整行变化，不能直接宣称已有跨层的局部撤销能力。

## 5. 渲染与旧版本兼容

旧 `orafo-artboard-canvas-v1`、profile digest、模块 bundle、旧 G04 固定 RenderPlan 均保留。新 comic renderer 显式版本和独立 profile/module SHA；可复用固定 Chromium/Node/字体二进制，不更换原 v1 编译结果。

服务器解析 Page→Panel 的有限两级图，校验同项目/分支/权限、源尺寸/SHA、无环和预算，得到只用于本次绘制的 display list。它不持久化另一份当前 properties。页内 panel 裁切、跨格元素、气泡/文字顺序由同一新模块用于编辑器预览和服务器实际 PNG。

- 旧三类图层输入保持原语义；无 comic 时仍原路径，新格式必须显式选择新 renderer。
- 老编辑器遇到 comic 扩展须转入支持该格式的编辑器或明确只读，不允许 flatMap 静默丢层后保存。
- 新 renderer 支持透明画布：整页、无字底板、透明文字/气泡层三个模式，显式定义气泡归文字层。原 v1 background 六位色限制不被改松。
- 字体固定真实 bytes/license，缺字/加载失败阻断；不 fallback 后声称排版相同，不静默缩字。溢出以实际文字布局报告，人审遮脸/可读性另记。
- 一次新渲染计划固定所有来源与具体输出模式/profile；最终验收预览直接加载该实际 PNG，下载同 SHA，草稿 Canvas 仅编辑预览。
- 原限额 8192 边长/33,554,432 像素、图源解码32M/100MiB与源包100MiB不可默默提高。长条超限先展示冲突；分块输出只能明确命名分页条带，不能宣称已得到一个完整长 PNG。
- 零外网、取消、wall/CPU/输出字节预算和前后权限/source gate 沿既有本地 Activity。渲染不消耗 provider 次数；图像生成只占明确图像/请求预算，不能再次把 image 的兼容 maxOutputTokens 当文本消耗。

## 6. 审核是依赖投影，不是图层属性里的布尔值

审核保留原作者、原时间、原范围、逐项明确回答与 dependencyDigest。几何/文字溢出检查只说所查范围。角色一致、对白目标、叙事连续、可读性、人工遮挡检查不可由算法默认通过。

每个检查只绑定实际依赖，例如文本原文+字体+框，或某 anchor+图源+尾线，或页 readingOrder+所选 Panel 叙事来源。GET 用同一个有效性函数计算 current effectiveState；原 accepted 回执不变。换一格底图只使该格相关锚/质量失效；全页排版/读序相关检查也按实际依赖失效，不能一概清全项目或保留假绿。

070 若使用，限方法准入/操作 canonical/候选索引/审核原件/包登记等审计表。不得新增第二份 panel、page、dialogue 或 timeline head。ContentLock、权限与 Source 链仍从原域读取。

## 7. 格转动画复用现有时间线

阅读导览先复用真实 ClipVisual+ClipPictureMotion/RenderPlanV5：局部裁切/静止、两端线性位移缩放有具体预算与帧 oracle。源 Panel 修订、固定图层/图片和文字显隐窗口记入使用的固定 recipe/source map。第二格分两次使用必须两个 usageId，第五格静止必须无运动，原 pageOrder/readingOrder 不变。

分层轻动效需将真实可分的底图/文字/气泡渲染成受控透明层，分别使用原 tracks/clips 和明确出入点；不能推断底图被遮挡部分。新增层显示/几何配方若原 RenderPlan 无表达能力，版本化扩展后用同一原渲染工作流执行，不另建动画时间系统。多层按25fps原采样逐帧核验。

生成动作须独立 provider capability+Run/Attempt，源无字底板，后叠原可编辑文字；实际支持的 image/video控制才开放。不为补齐菜单假装当前供应商可做深度/姿态/口型。阶段成果和完整漫画方法就绪分开，三条路线与实际可用能力逐项展示。

## 8. 源包与重开

实际 `source.orafo.zip` 沿原 ProjectExport/Import 规范，由固定依赖闭包构造 Snapshot，包括 Book/Page/Panel/角色或固定引用必要原件、所有图源 Take/Asset、文字/气泡/锚/阅读序、可选对应 clips 与必要稿源。不把整项目无关记忆、凭据或不可读参考一起导出。

扩展原 validate/remap/import，不新建漫画私有导入器。明确区分：

- Entity ID 和外部原对象引用需 remap；pageOrder/sourceEntityId/bookEntityId/shotEntityId/speakerEntityId 逐字段验证类型。
- layer/placement/anchor 是 owner 内部稳定 UUID，不加入全局 Entity 映射；同 owner 内引用保留，跨 owner 必须 ownerEntityId+localId，不能字符串猜测替换。
- 导入建立新 lineage，所有当前 pin 重新绑定新 Entity/Takes/Assets 实际 ID/hash，原 sourceRevision 审计保留在来源记录。不能仅依通用 remap 的 sourceRevision=1 就假称原审核继续有效。
- 旧审核原件放历史审计，不作新项目已确认授权。新项目必须重审后发布；普通编辑与导出草稿可继续。
- 原 v1 ZIP/三层输入维持。新可选 manifest 能力声明与严格 comic 属性检测使不支持的版本明确拒绝，不能静默扁平化。

真实闭环必须原 ImportProject 导入 → 改一句 text 层 → 移一格/改读序 → 刷新 → 再导出。比较其余 Panel ID映射、原图 SHA、其它句字节、角色锚/尾线依赖、新 PNG 与 source ZIP；不能仅检查 editable.json 存在。

## 9. 最小可实施顺序与交付门槛

1. 先冻结 schema/严格验证/原命令桥/part revisions/Archive roundtrip，实际一页六格；无 provider、无公开 builtin。
2. 补新 renderer 与同模块编辑桥，气泡形状/尾线/文字/锚、透明分层输出；旧三层与旧 profile 回归逐字对照。
3. 接既有 ProductionDomainProfile/Run/Attempt、纯视觉 compiler、逐格真实候选/人审/局部重做/完整恢复；不把稿本对白与审计记录正向拼进 image prompt。
4. 真实页PNG/长图或明确超限/底板/文字层/source ZIP登记+导入再编辑；包登记与人审不混为一个成功状态。
5. 同一原时间线的导览/分层动效及受支持生成动作分支验收。完整链就绪且 Root 逐页审图/实际浏览器核验后再注册真实 builtin。

所有切片继续指向整项完成；基础切片封件不算漫画完整。初次一页六格验证不冒称任意页数/超长图已测上限。

## 10. 必测负例与协调文件

- 两人同页/两页移动竞态、同component ABA、编辑别层后局部撤销不覆盖、旧图像候选与新来源混用。
- 已知底图换版仅本格锚待校准；字符扩写溢出、字体缺字、URL/递归panel/越界path/重复IDs/外scope引用/阅读序遗漏明确拒绝。
- TextRevision 与普通 entity.update 不能绕过计数或假绿；旧3图层、旧 G04 profile、旧 archive canonical不变。
- 原ID掉答→GET、临时lease失败后同ID有效proof、accepted/rejected跨方法全局占用，原unknown不重派。
- 实际透明RGBA/6格阅读序/尾线端点/源包导入修改再输出；6格12秒、第二格2uses、第五格静止、逐帧/PCM与原页不变。

预计独占 `internal/domain/comic_*`、`internal/data/comic_*`、`internal/harness/comic_method_*`、`internal/httpapi/comic_*`、独立renderer comic模块和未来Comic前缀FE。最小共享点明确三向合并：validate.go/property_refs.go/commands.go/text_revision.go/archive.go/asset_usage_impact.go、通用 editor格式门禁、DomainExecution/Run准入注册及历史排重。070 不占用 A069/C068；实际新父与所有 shared hunks 再交 Root。

## 11. 首片已选定的保守边界

- 保存预览固定同分支全部 Entity/Take 与本项目 Asset 依赖，任一相关原件变化都需重新预览；不通过猜测缩小锁范围。服务端持有原 Project 锁完成试算/提交，原命令回执保存确切 canonical 字节。
- 部件修订覆盖 metadata、layerOrder、anchorOrder、pageOrder、readingOrder 与各 layer/anchor；墓碑修订保留。局部撤销以新预览里的当前 Entity revision 与原部件 after 修订双重核对，保留未触及的现有图层。
- 原 branch.create 复用显式漫画引用 remap，局部ID/原修订不变，新分支真实对象ID改变；原 branch.merge 在漫画源或目标分支明确返回 unsupported_schema，不能当作已实现漫画跨分支合并。
- 此片不提供漫画 PNG 渲染、字体排版检验、人审通过、候选生成或公开 builtin。原工程 ZIP 包含真实源图及可编辑对象；旧编辑器须显式格式门禁。
