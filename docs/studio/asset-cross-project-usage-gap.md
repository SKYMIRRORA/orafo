# 跨项目素材使用与替换影响：只读差距审计

日期：2026-09-21。状态：源代码与规格审计、下一小单元建议；尚未实现新接口或 UI，未运行本提案的新测试。此任务只新增本文件，不修改产品、迁移或需求登记，不访问生产数据、不调用供应商。

> **2026-10-30 证伪注（Batch7）**：审计日之后已落地 `GET /assets/{assetID}/usage-impact`（`backend/internal/{domain,data,httpapi}/asset_usage_impact*.go`）与 web `asset-use` 读写（`web/lib/orafo/asset-use.ts`、`web/components/canvas/asset-use-editor.tsx`）。`docs/studio/requirements-evidence.json` 中 PF18.4 为 `partial`；矩阵已挂实现路径。下文保留 2026-09-21 只读审计原文与缺口表，不回写历史时点。仍缺项见 evidence.remaining（品牌/字幕/集合等完整扫描、跨项目批量替换写等）。

## 1. 规格归属与结论

主规格当前的正确编号是 **PF18.4「限制与替换影响」和 PX18**。PF18.3 是「智能建议可纠正」，不应将跨项目影响登记到它下面。

- [主规格 PF18.4 / PX18](../../ORAFO-完全重构开发命令.md)：替换先列出实际使用位置与受影响版本；替换一个素材前，能看清两个项目里的使用位置。
- 主规格 3.1 区分项目素材与工作区素材，要求共享同一资产体系。
- 主规格 6.3 要求逐 Clip 的替换计划、原/新 Take、源时间映射、目标使用位置与基础 TimelineRevision；相同片长不能代替内容对齐，只有选中的使用实例可以改变。
- 主规格 4 章明确“替换当前使用”“替换选定使用位置”“设为镜头默认”是独立命令。

**当前具备单项目单方案的使用展示、单 Clip 的显式替换，以及品牌包跨项目固定版本关系；缺少从一份素材出发、跨可访问项目与方案读取的统一影响清单。** 新关键词搜索只定位命中依据，没有补齐这个缺口。

最小下一单元应先完成真实的只读清单与定位，保留现有写命令。它可以证明“这些项目与方案确实保存了这些原件及引用”，不能据此声称全局替换、许可限制检查或全部历史影响已经完成。

## 2. 当前代码事实

| 部位 | 已有行为 | 缺口或限制 |
| --- | --- | --- |
| `backend/migrations/001_core.sql:17–23` | Asset 有 `workspace_id` 与唯一所属 `project_id`；`asset_hash(workspace_id,sha256)` 已有索引；Take、Clip 分别持有项目和分支身份 | 同字节原件不等于同一个 Asset，资产表没有通用跨项目逻辑素材族 |
| `backend/internal/assets/service.go:235–257` | command/Asset/Take ID 来自 workspace、project、operationID；保留原件 SHA、字节数与独立 provenance | 在两个项目上传同一文件会产生独立 AssetID；不能按 SHA 自动合并或宣称共用一条可变素材 |
| `backend/internal/httpapi/server.go:491`，`GET /api/v1/assets/{assetID}/usages` | 先用 `Store.Asset` 授权，再按精确 `t.asset_id` 连接 Take 与 Clip；返回 entityId/takeId/clipId/timelineId | 只有四个 ID，无项目/分支名、修订、选稿状态、轨道、源区间、分页或覆盖声明。无 Clip 的候选 Take 也产生一行，不能直接当作使用次数。未枚举其他 AssetID 的同字节副本；未加入画布、图层、Binding、品牌 pin 或冻结交付 |
| 同一 `assetUsages` handler | 目前查精确 AssetID 的所有 Take，没有分支过滤 | 输出不带分支，调用方无法区分两个方案。SQL 本身未逐行核验 Take/Clip/project/workspace 一致性，并且循环后没有检查 `rr.Err()`。正常写路径有 scope 约束，但新清单不能仅依赖此前写入一直正确；这里是静态防护缺口，不是已复现越权事件 |
| `studio/src/AssetsStudio.tsx:98` 的 `locationsForAsset` | 从当前 snapshot 计算 Clip、当前 adopted entity 的 BoardItem、`design` 顶层图片图层；详情显示当前方案 | 实际没有调用上面的 usages API。`Usage` 只有 key/entityId/文字，按钮只打开所属对象；缺项目/branch/Clip/图层精确定位。图层按对象聚合计数，未列每个 layer；`panel` 不在此扫描条件 |
| `studio/src/TakeCompare.tsx` | 候选的时间线使用数来自当前 `doc.clips`；采用会提交明确 `take.select` | 这不是全工作区使用数；候选采用与 Clip 替换保持分离，应继续保留 |
| `backend/internal/data/commands.go:669` | `take.select` 改同 entity、同 branch 的 selected 与 accepted，并更新 entity；没有改 Clip TakeID | “设为默认采用”不传播到已固定 Clip。清单必须表达这种差异 |
| `studio/src/Timeline.tsx:86`、`ClipReplacement.tsx` | 从单一使用实例进入，候选限制为该 entity；冻结原 Clip、Take、Asset 和项目/branch，展示映射，提交单 `usageId` | 当前没有跨项目选择器或全局替换入口；只读清单不能把它包装为批量替换能力 |
| `backend/internal/data/clip_replacement.go:53` | 在作用域、当前旧 Take、修订、轨道锁、真实时长、单调源映射与精确有理数校验后，只更新目标 Clip 并保存 replacement plan | 可复用它的单位置边界；它不是跨项目计划执行器。主规格中的全部关键帧、转场、字幕关联映射不能仅因这个函数存在就视为完整 |
| `backend/internal/data/brief_inputs.go:129,248` | Binding 保存 spec 与 source_snapshot；区分 fixed/current，解析已确认来源与固定旧版本 | 当前素材详情没有显示这些输入依赖；不能从 sourceEntity 当前选稿推断所有 Binding 都随之更新 |
| `backend/internal/data/brand_kit.go:177,266,554` | 已有品牌发布版本、项目 pin、版本内 `SourceAssetID→AssetID/SHA` 映射、`metadata.brandSource`、图层 `brandRef`；`BrandImpact` 已列引用项目和当前分支图层 | 这是可复用的真实跨项目来源关系，不能说系统完全没有跨项目来源。它限于品牌包，项目列表不等于每个项目的完整图层使用列表；不自动构成所有素材的影响清单 |
| `backend/internal/data/archive.go:476–505` | 工程导入重映射 Asset/Take/对象 ID；Take provenance 保存 sourceProject/sourceTake/sourceRevision/archiveSHA | 归档来源是历史审计，不是持续联动授权。不能仅凭导入字段就将远项目原件视为当前可读取或可写目标 |
| `backend/internal/data/delivery_source.go` | 固定作品来源汇总保留原件与 Clip 的源/节目区间，明确固定 snapshot SHA | 可复用固定来源的表达；不等于已有跨全部 delivery/checkpoint/历史 snapshot 的反向索引 |

现有 `Store.Projects` 有 100 条读取上限，`SnapshotBranch` 对部分资源有 5001 条探测上限。新跨项目清单不能在前端循环这些旧列表后自称全量。

一个具体的零计数反例：素材 A 仅被已确认的 fixed ReferenceBinding 引用，该对象当前采用改为 B，A 没有 Clip 或 design layer。`locationsForAsset(A)` 会返回空，界面显示“当前方案没有使用位置”，但 A 仍是保存中的固定输入依赖。这不代表现有计数算法算错了它所覆盖的三类位置；问题是覆盖说明不足，不能把该空列表用作替换/删除前的无引用证明。现有 `openEntity` 也只提交当前项目/分支的对象导航，不能精确定位任一 Clip。

源码搜索未见 usages 的独立 DTO、OpenAPI 精确响应声明或专属验收测试；上述旧 handler 不能直接作为新的完整合同。

## 3. 身份必须分开

### 3.1 同一个 Asset 的直接引用

以受权的 `assetId` 为入口，保留原件所属 project、SHA256、size。它在一个项目的多个方案中可以共用原件；方案克隆会产生新的 Take/Clip/entity 身份。每个使用实例按它自己的 projectId/branchId/resourceId 列出，不把多个方案合并成一行。

### 3.2 同字节的独立原件

跨项目普通上传按**实际保存的 SHA256 与 size**查找同字节 Asset，并清楚标为“内容相同的独立原件”。

- 每份仍保留实际 AssetID、所属项目、名称、MIME、metadata 与来源，不更改、去重或自动关联。
- 同名、相似缩略图、相似文字、相同时长都不是同字节证据；正文去 BOM 或规范化后的文本摘要也不能代替原文件 SHA。
- 这表示登记时已核对的原件字节身份，不表示此次清单重新下载并核验了对象存储；可读性未经探测时应保持未知，不虚构“原件在线”。
- 即使 SHA 一样，也不能继承另一项目的用途限制、确认状态、采用决定或使用授权。
- 没有匹配可见原件时可说“可访问范围内未发现内容相同的原件”，不能说世界上或其他权限范围不存在。

### 3.3 已有证明的固定来源

品牌引用可通过发布文档的 body hash、pin 中的固定 revision、local asset 映射及原件 SHA 核验为“来自同一固定来源”。`metadata.brandSource` 只能作定位线索，不能独自授予访问或证明一条真实 pin。必须验证相应 pin/发布内容/本地 AssetID 的一致性。

同字节匹配与固定来源可能同时成立。响应应保留两种证据，不把它们混为一个“自动跟随”开关。任意 metadata、URL 字符串、归档导入的来源描述不能成为无校验、无权限重查的递归跨项目遍历指令。

## 4. 建议的最小只读合同

以下是待批准的接口与实现合同，不是现有能力或已定稿 UI。

### 4.1 入口与权限

建议新增独立 GET，例如 `GET /api/v1/assets/{assetId}/usage-impact?scope=workspace&limit=50&cursor=…`；明确 scope，使用服务器已授权 Asset 作为查询锚，禁止用户直接传任意 SHA 来探测其他工作区是否存在某文件。旧 usages API 可暂留兼容，不静默改变旧响应语义。

权限采用当前实际模型：`Store.CheckProject`/`Store.Asset` 检查当前 workspace 的有效 membership。当前没有独立“某项目私有成员”ACL，UI 和测试不能伪造它已经存在。新接口仍应按每个输出项目统一走权限策略，以便将来收窄权限时不遗留旁路。

- owner/editor/viewer 的合法读取均可；项目归档不影响历史读取，必须显式返回 archived 状态，禁写由原命令层再次保证。
- 另一 workspace、撤销 membership、失效会话、不存在的锚不能返回名称、缩略图、数量、SHA 或跨项目关系；使用统一未授权/不可见错误，不泄漏隐藏项目计数。
- 在有界只读事务中枚举，返回前在同一 deadline 内重核当前权限；权限无法核实时不发布旧授权结果。
- `Cache-Control: no-store` 应覆盖成功和失败。不能依赖浏览器已缓存的 snapshot 来继续展示刚撤权的结果。
- 不返回 storage key、磁盘路径、供应商输入、未授权 runtime/实验数据或新的签名 URL。原件下载继续走既有受控端点。

### 4.2 清单项目与语义

每个可定位条目至少带：实际 projectId/name/status/revision、branchId/name/headRevision、AssetID/SHA/size、关系类型与证据、使用类型与稳定 ID、所在对象 ID/name/revision、相关 TakeID/revision/selected。字段对该使用类型不适用时保持明确缺省，不能猜一个“默认版本”。

首个单元建议包含下列**当前保存状态**，并区分“实际展示位置”“固定输入依赖”“保留的候选/固定包”。

| 类型 | 必要定位 | 对采用变更的解释 |
| --- | --- | --- |
| Clip | clipId/revision、timelineId/revision、trackId/name/locked、节目 start/duration/timebase、源 in/out/sourceTimebase、rate、fixed TakeID | 固定引用。改 entity 当前采用不改此 Clip；需要独立替换计划 |
| 画布采用展示 | boardItemId/revision、entityId、当前已选 Take、隐藏状态 | 当前画布展示取决于当前采用；隐藏仍是保存的位置，应明确标记 |
| 设计/分镜图层 | entityId/revision、layerId、layer 类型/名称、实际 assetId，若有 brandRef 列固定发布版 | 固定 layer AssetID，按实际图层展开，不能仅给“用于 3 层”的聚合 |
| ReferenceBinding | bindingId/revision、targetEntity/project scope、status、fixed/current、实际解析的 Take/Asset 与 source revision | 已确认 current 输入与 fixed 快照分开；proposed/rejected/removed 不当作生效输入 |
| 转录与字幕来源 | transcriptId/revision/segment 或 captionId/sourceAnchor、实际固定 Asset/Take、源毫秒及需要复核状态 | 固定原件证据，不能因为当前采用改变就重绑定、重转录或覆盖字幕 |
| 品牌项目 pin | pinId/revision、kitId、固定发布 revision/hash、当前 pin 版与保留旧版、local Asset 映射 | 保留固定依赖不等于已放置图层；放置图层另列，不能把 pin 数当使用位置数 |
| 未采用 Take | takeId/revision、entity、candidate/accepted/rejected/selected | 只属于候选/版本库存，单独统计，不制造不存在的 Clip 或画布位置 |

Collections、一般 provenance、所有交付/检查点/历史 snapshot、所有媒体派生关系、外部已下载文件不宜在首片中靠任意 JSON 全文搜索冒充精确引用。若尚未实现某类读取，返回 `notScanned` 的明确类别，并在界面说明“当前清单覆盖什么”。完整 PF18.4 仍需继续实现未覆盖的真实引用与用途限制检查。

### 4.3 分页、版本与“不知道”

- 使用稳定排序与有界分页，不复用被截断的 100 项项目列表；服务端返回 nextCursor、本页范围及覆盖状态。
- 首片建议每页 50、最大 100，扫描量与 deadline 使用集中常量；具体上限在实现前定稿并测试。上限到达、坏 JSON、缺失绑定不能被当作“0 使用”。部分受损记录可隔离时保留其他合法结果，并给出可访问范围内的 invalid/partial 计数；无法保证权限或一致性则整次拒绝。
- cursor 绑定锚 AssetID/原件身份、workspace、scope、过滤、实际读取的项目/branch 修订与来源摘要。相关关系或候选集合变化使旧页失效，返回 409 要求重新读取；不能拼接两个不同版本的总数。
- `complete` 只表示声明覆盖的当前记录类型已经读完，不表示所有历史、外部副本或未来下游都已查清。`notScanned` 不能被总计隐藏。
- 采用次数、Clip 实例数、图层数、输入绑定数、保留版本数分别计数。一个 Take 出现在两个 Clip 中就是两个使用，两个 branch 的相同逻辑对象也是两个具体方案位置。
- UI 加载失败保留旧结果时需显式标为旧数据，不能继续说“没有其他影响”；403/404/撤权清除内容。离线可查看已允许保留的信息时也不能声称已完成当前核验。

### 4.4 精确定位与写入边界

点击位置只导航，携带 projectId、branchId、surface 与 stable resource IDs。Clip 应打开指定方案的指定 usage，而非仅“所属对象”；图层应定位固定 entity/layer；来源已变化或不可见时返回读取提示，不创建替代对象。

本单元所有请求只读，不能提交 `commands`、Run、采用、替换、重新导入、转录或代理重建。若后续要连接到替换流程：

1. “查看影响”不是授权“全部替换”。同字节关系、已查看两个项目、选中一行均不隐含写许可。
2. 进入现有单 Clip 替换时重新读取原项目/branch/Clip/Take/asset，重新验证 role/archive/lease/锁/CAS；原只读清单摘要不是可永久复用的写授权。
3. 不把跨项目 AssetID 直接塞进该 Clip 的 newTakeId；候选必须是合法目标项目、branch 与 entity 下已有的 Take。跨项目复制或替代建立属于另一个明确操作。
4. 新素材即使相同片长、相同 SHA 或同品牌，也不能跳过源时间映射。未涉及 Clip、默认采用、音乐、字幕、原件、发布版本与已交付文件保持原身份。
5. 固定交付、历史 snapshot、原件 byte 内容不会随未来采用自动改写。未检索这些历史不能宣称“只影响这两处”或给出可删除原件结论。
6. 将来出现跨多项目批量替换时，每个项目都需要各自原子准入与可核验回执；本提案不新增分布式批量写事务或自动补偿重试。

## 5. 可复用实现与测试

### 可直接复用的基础

- `Store.CheckProject`、`Asset`、`branchRow` 与 `SnapshotBranch` 的权限和 repeatable-read 模式；新跨项目投影应直接做有界查询，避免拉取所有完整作品 snapshot。
- 现有 `asset_hash(workspace_id,sha256)` 索引及资产不可变字节身份；是否需要新复合索引应由实际查询计划决定，不预先启动迁移。
- `BrandImpact` / `brandImpact` 的发布版与图层定位，以及 `BrandPin` 的固定映射；需补统一合法投影和类型区分，不复制第二套品牌发布逻辑。
- `ReferenceSpec`、`source_snapshot`、转录 Source、Caption sourceAnchor 的真实固定来源；使用各自既有校验规则，不用 URL 字符串或任意JSON字段推断可执行关系。
- 新资产搜索的 no-store/严格参数/权限重核/partial/游标失效测试方式；查询本身不调用检索模型，不需要 embedding。
- `ClipReplacement`、`createClipReplacementPlan` 与单 `clip.replaceTake` 原命令作为后续明确单位置编辑入口。本轮不修改它们。

### 现有回归夹具可复用，不能冒充新清单已测

| 文件 / 测试 | 可复用事实 |
| --- | --- |
| `backend/internal/httpapi/brand_kit_test.go` / `TestBrandKitsHTTPFixedVersionsGeometryArchiveAndProof` | 真实 PNG 字节、两个使用项目各自 pin、独立升级、旧图层不被改写、归档来源与 proof |
| `backend/internal/data/branches_test.go` / `TestBranchesIndependentTimelineImmutableAssetsAndSelectiveMerge` | 同原件、多方案的独立 Take/Clip/对象，禁止混为一个使用位置 |
| `backend/internal/data/clip_replacement_test.go` / `TestClipReplacementProtectsUsagesAndRequiresVerifiedMapping` | 一个 Take 的两次独立 Clip 使用；只改目标、映射边界、持久 plan、undo |
| `packages/timeline-core/test/timeline.test.ts` | 5–8 秒映射到 0–3 秒、未选 Clip 保持、缺映射/精度/范围/余量检查 |
| `backend/internal/data/brief_test.go` / `TestReferenceBindingStableIdentitySnapshotDeletionAndScope`、`TestReferenceBindingBranchCloneRetainsIdentityAndHistory` | fixed/current、source snapshot、撤销及分支引用身份 |
| `backend/internal/assetsearch/service_test.go` / `TestServicePGTranscriptFixedSourceSurvivesTakeAdoptionRevision` | 当前采用和 Take revision 变化不能让固定原件来源换掉 |
| `backend/internal/httpapi/import_test.go` / `TestEditableArchiveRoundTripRemapsIdentityAtomically` | 归档导入后新 identity、同源原件与旧审计保持可区分 |
| `backend/internal/data/delivery_extended_test.go` / `TestDeliverySourceFixedGraphNotesAndProof` | 已固定作品的 source snapshot/原件/使用范围，不能由当前选稿重建历史 |
| `backend/internal/httpapi/asset_search_test.go`、`storage_test.go` | 真会话、viewer、撤权、无副作用计数、no-store、原件 SHA 与缓存鉴权 |

### 新单元必须新增的最小验收矩阵

1. 同一 workspace 的两个独立项目上传同一真实文件，各有不同 AssetID；项目 A 两个 Clip、项目 B 一个 Clip，清单保留 3 个精确位置、2 个原件身份。另一个同名不同 SHA 文件不得纳入。
2. 一个项目克隆 branch 后，当前默认采用与旧 Clip 固定 Take 不同；清单逐 branch 列出真实 ID/修订，定位进入正确使用位置。切换默认采用不改固定 Clip。
3. 两项目品牌 pin 不同发布版，保留旧 pin/旧图层；同字节旁路上传标独立原件，不能冒充品牌血缘。仅 metadata 伪造 brandSource 的资产不能获得固定来源标签。
4. 同 Asset 同时用于画布、design/panel 两个 layer、固定/当前 Binding 与转录来源；真实使用与保留候选各自统计。proposed/rejected/removed 输入和隐藏 BoardItem 状态明确。
5. viewer 能读取，不能借导航触发写入；归档项目列出为归档；不同 workspace、失效会员、分页中途撤权、伪造 scope/ID 不泄漏名称、数量或原文。
6. 超过单页与旧项目列表 100 条时可继续读取；相关关系变化、坏记录从一个值变成另一个值使旧 cursor 409；扫描上限与部分无效引用显式 partial，不展示“完整无使用”。
7. GET 前后逐项目 snapshot、原件 SHA、selected Take、Clip 参数、Binding、pin 与 commands/outbox/runtime/transcription 计数一致。
8. 桌面与 390/320 实机核对项目/方案分组、精确定位、长名字、只读归档、loading/error/offline/stale/revoked；新控件仍需官方参考→imagegen→自审→根审后再实现。

## 6. 推荐交付顺序与仍未覆盖的范围

先由根任务定稿第 3–4 节的身份、覆盖与权限合同，再设计只读清单；后端新增独立有界投影、HTTP 精确契约与上述真实测试，UI 接入素材详情，并验证两个实际自有项目。之后另做与现有单 Clip 替换入口的精确导航联结。

这一单元不自动完成 PF18.4 的用途限制、来源证明、许可期限与交付检查，也不完成工作区素材库的通用来源版本族、全历史影响索引、跨项目批量替换或 PF18.5 的失联原件重新关联。以上范围应继续保留未完成状态。
