# 结构化剧本、场次与镜头覆盖领域方案

日期：2026-09-16。阶段：原领域提案与后续裁决记录。当前已实现可验证子集，见 `../api-structured-scripts.md` 和 `../../evidence/script-coverage/README.md`。正式迁移为 023_script_coverage.sql；以下更广范围不等于全部已实现。

## 1. 需求与现状

依据主文 PF07.1、PF07.3、5.16、6.1、6.5，以及画布深设计13.3：支持场次、动作、人物、对白、括注、转场；导入保留不确定原文；身份不靠镜号匹配。覆盖要求来自原文与明确决定，可以一对多、多对一。出图成功、有人选、人工认为叙事足够是不同事实。

现有 `studio/src/editors.tsx` 的 TextEditor 为 Tiptap StarterKit，保存 `creative_entities.content` 与 `properties.richText`。`scriptBlocks` 仅在后端属性白名单，不是完整类型或持久契约。`Workbench.tsx` 的 Storyboard 按 `shotNumber` 排序，展示序号还按列表下标；现有 Shot 是独立实体。`Clip.id` 是独立使用身份，引用确定 Take 并保存整数tick/timebase。Brief 事实/约束有来源与独立修订，不能由剧本提取升级为已确认事实。

**裁决**：不回填或自动解析现有文稿，不改变未开启结构化编辑的旧 TextEditor。用户明确建立结构化稿时保存不可变原件快照，再提交已核对的块。开启后专用结构是唯一可写正文，旧 `entity.update` 不得旁路重写正文/结构；标题等无关字段仍可用原命令。原 `content` 是兼容检索/预览投影，不能成为第二份可独立修改的正文。原始 richText 永久保留在来源修订，并可查看/导出。

## 2. 官方参考及采用边界

| 官方资料 | 观察 | ORAFO 裁决 |
|---|---|---|
| [Celtx 写作元素](https://support.celtx.com/hc/en-us/articles/6737919352471-Writing-Resources)、[人物/对白/括注](https://support.celtx.com/hc/en-us/articles/6741606249367-Character-Dialogue-Parentheticals) | 元素下拉和相邻对白格式，使结构可见而不要求作者理解数据库 | 保留类型选择与角色引用；同名文字不自动合并人物，中文不依赖大写推断角色。首版结构块纯文本，去掉B/I，旧富文本保留原件。 |
| [Celtx 场次标题](https://support.celtx.com/hc/en-us/articles/6739587682839-Scene-Headings) | 场次说明剧情的地点/时段，拍摄地另有语义 | ScriptScene、Location实体、3D SceneDocument、画布位置分开。 |
| [StudioBinder 原文标镜](https://support.studiobinder.com/en/articles/10330842-how-to-use-the-shot-tagger-feature-in-shot-lists) | 从原文选中对白/动作，再建立镜头描述 | 选中源块/原文定位建立需求与补镜提案；不会直接创建媒体或改剪辑。 |
| [StudioBinder 保存与同步](https://support.studiobinder.com/en/articles/10328217-syncing-vs-saving-what-s-the-difference)、[场号变化导致标签缺失](https://support.studiobinder.com/en/articles/3009805-why-did-my-tagged-elements-disappear) | 保存剧本与推送制作资料分开；按场号同步存在关联敏感性 | 采用动作分开；身份使用UUID，序号仅显示。再解析走稳定来源差异，不按场号重建镜头。 |
| [Boords 新建分镜](https://help.boords.com/en/articles/1284487-creating-a-storyboard) | 可从空白、剧本或图片起步，文稿与画格有并列入口 | 不强制项目先有剧本；本轮手动明确拆镜，不默认调用模型或生成图片。 |
| [Fountain 官方语法](https://fountain.io/syntax/) | 场次、人物、对白、括注、强制元素与原文换行有明确语法 | 支持适用子集；中文用显式强制类型或人工确认。未知/歧义段保留原字节和行范围，不猜人物、场次或剧情。 |

以上是流程与控件参考，不复制其自动同步/自动制作策略，也不声称本实现兼容全部外部功能。

## 3. 稳定领域对象

| 对象 | 身份及修订 | 内容 |
|---|---|---|
| ScriptDocument | 独立UUID，绑定同分支script实体；revision单调增加 | 当前有序块、场次与原件来源；整体CAS。 |
| ScriptSource | 不可变UUID、SHA-256、原实体revision/文件来源 | 原content、原richText与原始UTF-8文本，保存解析前原件与换行。 |
| ScriptBlock | 稳定UUID，独立contentRevision，所属ScriptDocument | kind为scene/action/character/dialogue/parenthetical/transition/raw；text、sceneId、speakerEntityId、cueBlockId、sourceAnchor、deleted标记。 |
| ScriptScene | 稳定UUID，独立revision | headingBlockId、可选Location引用、显示场号；场号不参与身份匹配。首个场次前的块可sceneId为空。 |
| CoverageRequirement | 稳定UUID、revision，属于script和场次 | 明确的叙事要求、类别、来源块/修订/原文范围/引用、author origin、active/omitted/retired和原因。自动分析只能proposed，不直接成为确认事实。 |
| CoverageLink | 稳定UUID、revision，连接requirement和Shot/Panel | 固定目标身份/快照、可选Take及源时间区间、可选独立usage身份与revision；多对多。 |
| CoverageConfirmation | 不可变UUID | 人工确认的requirementRevision、source block revision、精确linkRevision、Take/Asset hash、可选usageRevision、确认人和理由；是证据，不能只挂在Shot上。 |
| ScriptProposal | 稳定UUID、revision，导入或拆镜提案 | 基础script/实体修订、不可变输入摘要、逐项决定、稳定目标UUID、前后差异、appliedCommandId。 |

### 身份与文本锚点

- `block.id` 不从内容hash、数组位置、场号、姓名推导。文字编辑和重排保留ID；插入新块生成新ID。显式拆分产生新ID并记录前身；合并保留选定块ID并将其他块归档为前身，相关覆盖标待复核。
- 每个锚点同时记录 `blockId`、`blockContentRevision`、`scriptRevision`、`start/end`、`offsetUnit=unicode_scalar`、原文quote与hash。区间是左闭右开。UI显式转换UTF-16，不把JS字符串下标作为跨语言真值。
- 移动或改显示场号不改变块内容revision；修改相关文字/角色/场次语义会改变。旧引用仍可回到历史快照，新确认必须核验当前来源。
- 人物名称和角色实体ID分开。未关联的“阿岚”仍是原始cue，不创建新Character；人物更名不改变已绑定身份。人物被删则显示失效，不能按同名自动重连。
- Shot/Panel删除不级联删除需求、链接历史或人工证据。读取时发现目标缺失就计算为断链；索引清理不能把缺口隐藏。删除正在使用的实体沿现有显式删除合同处理，本功能不会代发删除Clip命令。

## 4. 覆盖状态与变化

不能使用一个可手写的 `covered=true`。服务端返回以下独立信息：

1. `planning`: unplanned / linked。
2. `material`: none / candidate / available / missing。available要求精确素材存在、可读取并符合类别；不是艺术质量判断。
3. `review`: unconfirmed / confirmed / needs_review。confirmed必须存在仍有效的人工作品证据。修改相关原文、链接、固定Take、usage范围会使相应证据待复核。
4. `disposition`: active / intentionally_omitted / retired。故意省略要保存作者、理由与修订，不等于人工确认已覆盖。

显示优先级：来源/目标断链或证据变化先显示“需复核/覆盖缺口”；再显示“人工确认足够”“有可用素材”“已有候选”“已有计划”“未规划”。故意省略独立列示。没有镜头数量或景别齐全得分。

对象改用Take3不会把固定Take2的旧证据改写成Take3。若用户仍选择以Take2作为覆盖材料，可保留它的历史判断，同时当前方案提示采用来源不同；重新确认当前方案必须明确核对。Take2不可读或相关原文改动时不能保留绿色。场次汇总只显示实际条数，不把截图中示例计数写进产品。

## 5. 命令与API草案

全部修改经已有CommandService，含workspace/project/branch授权、当前成员角色、commandId幂等、期望revision、事件与历史。未知回执只查询相同commandId，不能再造proposal或Shot ID。

| 命令 | 可修改的内容 | 不触及的内容 |
|---|---|---|
| `script.initialize` | 保留原件；建立用户核对的文档/场次/块；投影正文 | Take、Clip、已有Shot、Brief事实 |
| `script.save` | 块文本/类型/角色/顺序；新增不可变修订；相关覆盖待复核 | 自动拆镜、采用、时间线 |
| `script.import.propose` | UTF-8/Fountain解析候选与原文锚点；未知段raw | 当前正文和人物目录 |
| `script.import.apply` | 按明确选择应用导入diff；原文永存 | 自动删除旧块/镜头；不确定身份不匹配 |
| `coverage.requirement.upsert` | 明确叙事要求与来源；可选择有意省略并写原因 | 不修改来源原文/Brief权威 |
| `coverage.link.upsert/remove` | 某要求与明确Shot/Panel/Take/usage的关联 | 不采用Take、不删素材/Clip |
| `coverage.confirm` | 对固定源和作品证据的人工确认记录 | 不使其他要求自动成功 |
| `script.shots.propose` | 从已保存源建立可编辑补镜计划，可关联已有Shot | 不创建正式镜头/媒体 |
| `script.shots.apply` | 明确选中项新增Shot与coverage link；确定UUID；独立命令原子应用 | 不更新已有Shot字段、Take.selected、Clip或Sequence顺序 |

首版的提案只新增或关联，不包含自动重写既有镜头。后续镜头修订须逐字段before/after与基础Shot revision，保护用户手改；没有可靠对应就保留未匹配项让人决定。源修订变化、角色撤权或目标变化使提交暂停，草稿保留。

只读GET建议：`/scripts/{entityId}` 当前结构/原件标识；`/scripts/{entityId}/revisions/{revision}`；`/scripts/{entityId}/coverage?sceneId=...` 返回需求/链接/计算状态及失效原因。禁止API直接任意设置人工确认状态。

## 6. 编辑和导入契约

- 现有script第一次打开仍可阅读旧稿，结构化按钮必须明确“保留原稿并建立结构化稿”。默认候选为raw段，不按启发式把中文作者文本变成已确认对白。Fountain明确语法可给类型候选，但引用人物仍需明确绑定。
- 初版专用块用纯文本编辑；图稿B/I需移除，不以整份StarterKit文档和块数组同时当可写真值。旧richText不是迁移时丢弃，而是不可变source快照。
- 原文不确定、未知Fountain扩展、笔记/boneyard/双对白等不支持语法要原样保留并标注。不可把注释自动放入对白或去掉用户原文；可导出原始文件，以及明确声明支持子集的结构化TXT/Fountain。
- 本机草稿按账户/workspace/project/branch/script隔离，记录基础revision。刷新重开仍用原基线。撤权后禁止写服务器；同一用户恢复权限后可核对草稿。提供复制/下载草稿，不自动重基。
- “设为覆盖要求”仅可引用已保存版本；脏稿按钮禁用并解释先保存。选择原文、选择块、人物引用与播放选区不混用。
- 小屏分为剧本和覆盖列表，不把桌面矩阵缩小。页脚正常占位或明确底部padding，长正文、虚拟键盘、定位原文后焦点仍需真实浏览器验收。

## 7. 持久化与整合顺序

原逐表草案见同目录 `script-coverage-migration.sql`，已由根代理批准改成 script_documents 聚合 JSON + script_revisions 不可变历史，正式迁移 023_script_coverage.sql。源件放 original_document；scenes/blocks/requirements/links/confirmations/proposals 各保留稳定文档内 UUID，整体 CAS。所有记录保存branch scope，现有分支fork/export/import/merge须增表映射，跨项目包重映射独立资源script/Shot/Take/Asset；scene/block/requirement/link是文档内身份，保留稳定UUID；源锚来源命名空间保留原值，保留原件SHA。未实现可移植性前不得宣布完整领域交付。

最小公共接入预计：`domain.Snapshot`、`data.store`快照、`data/commands.go`派发/可撤销表、`httpapi/server.go`注册、`httpapi/openapi.go`契约、`packages/editor-core/src/domain.ts`新增snapshot/command类型；`editors.tsx`按结构化状态/入口打开独立ScriptStudio。Workbench由root集成，不并改。实体正文更新/删除守卫需单独小补，不重写整个commands文件。

## 8. 必须通过的反例

1. 中文/emoji/组合字符/换行导入与导出；不确定原文无丢字，未匹配人物不自动创建。
2. 重排场次、插入新场、改场号后block/人物/Shot关联稳定，已采用Take和Clip哈希快照不变。
3. 分块拆分/合并后旧源可看，受影响覆盖待复核，不静默迁移确认。
4. 一条Shot覆盖两要求、同一要求链接两Shot，人工只确认一个范围不会升级其他项。
5. 删镜/不可读资产/相关原文变更重新显露缺口；仅换标题或画布坐标不误判覆盖变化。
6. 补镜提案apply三次并发和提交后丢回执仍恰一Shot/一Link，无Take/Clip写入。
7. 两客户端CAS冲突保留草稿；撤权/跨分支伪造角色和source ID拒绝；未知回执沿原命令读取。
8. 分支和项目包往返保留块身份映射、关系、原稿；不能映射的来源标失效，不按同名误连。
9. 1440、1920与390真实浏览器验证所有可见控件，IME不拆词、键盘焦点/返回、长页无页脚遮挡；设计图不替代验收。
