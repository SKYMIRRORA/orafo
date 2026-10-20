# 素材资料与批量整理后端实施计划

2026-09-21，依据 `design/asset-organization-contract.md` 的七项裁决。本文只规划；未创建迁移、修改代码、运行构建或测试。**迁移036预留本功能，035属于Prompt任务。** 当前桌面v3编辑态已经独立看图；服务端预览、导入和异常图仍需各自审核，不以本计划代替图审。

## 1. 范围与数据所有权

- PF18.1包含文件/文件夹导入、持续进度、重复审阅、显示名/标签/用途/素材集合、恢复与撤销，以下四单元全部交付后才能验收这一条。
- `Asset`继续保存原件身份、原文件名、字节、SHA、探测事实和provenance。`assets.metadata`现有来源事实不得写入用户标签。Take、Clip、BoardItem不因整理被修改。
- `AssetMetadata`是项目级可变资料，同项目各方案读取同一份。`SavedCollection v2`仍是方案级素材集合，与作品集合v1共用已有集合生命周期，但不混装成员。
- 当前上传完成仍经 `asset.import`创建可用Entity/Take/BoardItem，导入核对页明确说明。整理流程不偷偷改为asset-only导入。
- PX18还包括带命中证据的搜索与跨项目替换影响；本功能仅覆盖其批量整理部分，不关闭整个PX18。

## 2. 036迁移建议

### `asset_metadata`

项目级表，独立UUID `id`，另有 `workspace_id`、`project_id`、唯一 `asset_id`、`display_name`、`tags`、`purpose`、`revision`、`created_at`、`updated_at`。不要以assetId兼作metadataId：现有归档图验证要求各资源ID唯一，CAS也按资源ID索引。

三个业务字段分别保存最后写入的 `*_revision` 和 `*_command_id`。名称、标签、用途是独立字段；标签数组整体视为一个字段，明确保留用户顺序/去重规则。建议限制：名称1–300个Unicode字符、用途最多500字符、最多50标签/每标签1–80字符，禁止NUL；API capabilities返回实际限制，前后端一致。不同原件允许同显示名，以assetId辨别。

存量Asset回填默认资料（displayName=原文件名、tags=[]、purpose=''、revision=1、字段commandId为空）；未来 `asset.import` 同事务创建默认资料。回填不改原Asset或现有对象标题。主外键和查询必须约束asset与metadata属于同项目/工作区。

### `asset_organization_batches`

以commandId关联批次的查询索引，保存actor、workspace/project、原branchId、确切有序assetIds、规范化规则、previewDigest、创建时间及撤销关联。**before/after/字段变化仍以现有commands.changes和entity_revisions为权威**，不另写一份可独立修改的历史。

执行器最后才插入commands，若此表在apply中写入并设置外键，使用事务结束检查的外键，或在记录命令后的同事务收尾阶段写索引；不能跨事务留下已应用但查不到批次的窗口。

### `collection_asset_member_versions`

为v2素材集合保存每个固定成员的变更代次与最后commandId，键 `(collection_id,asset_id)`；移除保留tombstone，避免移出再加入的ABA无法识别。实际成员/排序仍由collection.definition权威保存，这张表只跟踪来源，不成为第二套可写成员列表。

所有v2成员修改通道，包括批量整理、collection.save、undo、导入/分支克隆/merge，均更新或重新初始化标记。否则用户可从另一入口绕过撤销防冲突。

### 导入批次与路径

同036加入 `import_batches`、`import_batch_items`（稳定batch/itemId、owner、project/branch、相对路径、原文件名、size、可空SHA、绑定uploadId、重复决策、terminal结果和revision），并给 `upload_sessions`增加规范化relative_path及可空batch/item关联。未计算SHA的item可以登记，不能伪造UploadSession为已创建。

原始文件内容不会存入批次表；File对象仅浏览器本机可用。状态包括待校验、需重新选文件、传输中、校验中、完成、失败、跳过，避免把“跳过”复用为上传完成。

## 3. 现有文件的必要接点

| 文件 | 实施内容 |
| --- | --- |
| `backend/internal/domain/types.go`、`packages/editor-core/src/domain.ts` | 增加显式Scope.assetIds、AssetMetadata/批次契约、Snapshot.assetMetadata；旧命令不要求assetIds，新增命令严格检查 |
| 新 `backend/internal/domain/asset_organization.go` | 严格规则schema、名称计算、标签集合操作、字段diff、排序与规范化digest；纯函数不写数据库 |
| 新 `backend/internal/data/asset_organization.go` | 资料查询、预览、批次receipt/history、事务apply、专属undo；全部复用Principal与CommandService |
| `backend/internal/data/commands.go` | 资源表注册、命令分发、scopedAsset；处理项目级insert例外、asset.import默认资料、受控变化记录/事件。保留asset.*不可撤销门禁 |
| `backend/internal/data/store.go` | 同一Snapshot读取项目级metadata，不加branch_id条件；素材API返回明确metadata id/revision |
| 新 `backend/internal/httpapi/asset_organization.go`、`asset_organization_openapi.go` | 查询与preview/receipt/history路由、OpenAPI输入输出和标准错误；注册到server/OpenAPI总入口 |
| `backend/internal/domain/collection.go`、`data/collections.go`、`httpapi/collections_openapi.go` | v1/v2解析与合法成员检查、素材成员解析/差量；拒绝v2调用collection.place |
| `backend/internal/data/archive.go`、`collection_archive.go`、`backend/internal/assets/archive.go` | metadata独立资源的导出/验证/导入、assetId映射、旧包默认资料、v2成员映射与原件SHA检查 |
| `backend/internal/data/branches.go`、`branch_merge.go` | metadata不克隆；集合克隆/合并的asset成员ID保持共享原件身份；成员来源标记初始化/更新 |
| `backend/internal/uploads/service.go`、`httpapi/uploads*.go` | 相对路径/批次item绑定、恢复、当前项目查重、逐项状态和权限；保留现有冻结uploadId与SHA幂等 |
| `studio/src/uploadClient.ts`、`UploadTasks.tsx` | 在hash之前保存全批清单，逐项失败不终止其余，目录File匹配与重复决策；仍复用hash worker与分片服务 |
| `studio/src/collectionsModel.ts`、`collectionsSubmission.ts` | 判别联合类型，旧v1草稿保留；新批次intent单独注册类型与GET回执核验 |
| `studio/src/AssetsStudio.tsx`、`localDraftJournal.ts`、`useProject.ts` | 资料呈现/批次编辑草稿、项目共用事件刷新、当前方案集合范围。UI等图稿通过后实现 |

特别注意：`commandTx.insert`当前“只要kind不是asset就写branch_id”；仅不加入branchResourceTables还不够，新增项目级metadata必须明确排除。`store.snapshot`与`ValidateArchiveGraph`也把asset当唯一无branch资源，必须同时修改。避免复用广泛字符串规则而放松其它资源的分支检查。

## 4. 命令和查询设计

命令建议使用独立族 `assetMetadata.organize`、`assetMetadata.undo`；输入仍是完整CommandEnvelope。不要解除 `strings.HasPrefix(kind,"asset.")` 禁撤销来让整理可逆。

- `GET /projects/{id}/asset-metadata`：当前项目有权资料和真实capabilities；可按assetIds查询，不能绕过项目权限。
- `POST /projects/{id}/asset-organization/preview`：纯读取；输入branchId、有序assetIds、完整规则、集合目标。服务端一致性快照返回全部before/after/diff、metadata revisions、集合revision/成员差量、digest；不创建command或预留原件。
- `assetMetadata.organize`：同一规范化规则、顺序与digest、确切asset scope和expectedRevisions。一次事务应用所有资料和集合差量。
- `GET /projects/{id}/asset-organization/batches`：按时间游标的持久批次历史，标明项目资料共用与原集合所属方案。
- `GET /projects/{id}/asset-organization/commands/{commandId}`：只读核验原type/actor/project/branch/digest/result，404明确不证明请求没到。
- `POST .../batches/{commandId}/undo-preview`与`assetMetadata.undo`：固定原命令与待回退字段/成员，完整冲突说明；执行重新验证同一预览。

receipt核验必须同时检查登录主体与原提交actor，不能仅凭commandId读取其他人的敏感before/after。编辑权限丢失后可以在仍有项目读取权时核验本人回执；写入/撤销仍实时验权。

## 5. 整批事务顺序

1. 沿用Execute验证Actor/Workspace/Project、项目聚合锁、锁后成员权限、幂等hash/原结果、项目归档状态。
2. 严格检查scope.assetIds与有序payload成员集合完全相等，拒绝重复/越项目/未知assetId。assetId和metadataId不能混用。
3. 按固定ID顺序读取metadata以及目标当前方案集合，核对metadata revision和集合revision/status/memberKind。已有项目锁仍保留，各资产查找必须scope完整。
4. 从锁内当前数据重新计算规范化规则、固定编号顺序、逐字段差量、集合实际增删及digest。不能相信客户端after值，也不因某项冲突擅自缩减N。
5. 任一差异/权限/归档/预览过期整批拒绝并给出冲突项；没有变化返回明确no_change，不制造空历史。预览可按影响资源revision锁定，不必因无关节点拖动一律过期。
6. 对有变化的字段patch，同时写该字段commandId/代次；集合只按差量修改现成员。记录Changes；禁止在此触碰Asset字节、Take、Clip、BoardItem。
7. 同事务写批次索引、现有entity_revisions/commands/domain_events/outbox。复用当前projectRevision与提交方案head递增行为，事件标明项目共用资料资源，其他方案也刷新。

`useProject`已订阅整个项目的事件并按projectRevision去重，仍需验证两个方案页面/素材库query都失效更新。不能只让发命令的页面刷新。

## 6. 字段撤销与ABA

现有通用undo只比 `current[field] == after[field]`，无法识别“他人改过同字段又改回”。新undo只允许原actor撤销原批次，并对每个实际写入字段要求其最后commandId/代次仍属于原批次；比较after值作为额外完整性检查。

回退业务值时，产生新的undo命令与新的字段写入标记，不能倒退revision或恢复旧commandId。保留原批次未涉及字段，包括后来编辑的用途/标签。任一有冲突则整个undo不提交，并保留预览，不把未冲突子集偷偷撤掉。

集合undo按原批次的asset成员差量处理。例如批次加入A、后来另一人加入B，撤销A应保留B；A移出再加入即使结果相同也因member代次不同拒绝。恢复被移出的成员时，保存原前后邻接锚来恢复相对顺序；若锚/显式排序被修改且无法无歧义恢复，返回具体order冲突。不能把原definition JSON整块覆盖回来。若实施者选择更保守的全集合revision冲突策略，需先更新合同/图稿，不能暗中改变“精确成员差量”承诺。

通用command.undo若遇到assetMetadata.organize必须路由相同领域校验，或明确拒绝并返回该批次专用撤销入口；不可保留一个绕过字段标记的通用路径。v2 collection.save、branch merge等所有成员写通道也维护标记。

## 7. 集合版本、克隆和导入

- v1继续原strict schema/version=1与作品对象解析，不能给旧请求暗添memberKind后使旧解码失效。v2要求显式memberKind=asset。PF18.1先支持固定手动素材成员；rules/excludedIds必须为空，禁止在没实现资产动态筛选时假装支持。此限制通过capabilities与UI一致返回。
- 两种定义使用明确判别解码并拒绝未知字段；v2合法成员只能来自当前项目Asset，不能是实体或另一个集合。已归档集合可查看/恢复，不能加入或移出；集合名/描述编辑不改变成员类型。
- 保持creative_collections现有branch归属和branch_identities。复制方案时，集合本身得到新物理ID；entity型成员按旧映射重建，asset型成员保持项目共享assetId。`branchRemap`目前会泛化处理pinnedIds/excludedIds/order，要用memberKind明确区分，不能靠“当前ids里碰巧没这个assetId”保持正确。
- branch merge同样验证v2类型/资产可达性，更新成员标记，资料自身不出现在分支diff或merge资源中。
- 工程包跨项目导入时assetId需要重映射；metadata.assetId与v2成员同步映射，新metadataId也生成。旧包没有metadata时生成默认资料。资料字段来源commandId以及成员写入标记重建为导入基线，不把来源项目commandId变成新项目的可撤销授权。
- 原项目的批次历史可作为只读来源说明导出，但导入项目不能撤销来源项目命令。原件缺失/非法成员/错误kind在暂存写入前拒绝。

## 8. 文件夹、查重与恢复依赖

目录选择后先形成稳定manifest，完整保存100项路径/size/itemId再处理。每项支持“不支持/超限/空文件”独立失败；继续其余合法项。相对路径将反斜线统一分隔符，但拒绝盘符、UNC、绝对路径、`.`/`..`段、NUL及过长/过多层；不把路径拼进原件storage key。

重新选择目录时按相对路径+size匹配候选，再用SHA核对，不能按文件名直接复用uploadId；缺少/多出/内容改变分别可见。已完成项目从服务器拿assetId；没有File对象显示待重新选择，不能声称正在后台发送。

查重的权威判断为服务器当前项目Asset SHA+size；客户端hash是上传声明，complete仍实际校验全部字节。还要处理同批次两个相同文件与查重后并发新增相同原件；不能用全库查重结果泄露其它项目。

“保留另一份”分配独立uploadId并获得独立登记；“跳过”记录理由与被比对assetId，不触发complete。原件字节存储去重与登记身份分开。相同名字但不同SHA仅提示，默认不覆盖。

上传服务现有verify路径在404后可能以原id重建session，complete也可幂等重试；这属于上传已冻结意图恢复，不能拿来实现批量资料提交的“只GET核验”按钮。两套状态机共享UI术语时仍需明确行为不同。

## 9. 合并顺序与可验收证据

1. **资料与批次核心**：036相关表、严格schema、asset scope、默认metadata、preview/apply/receipt/history/专属undo。测试跨方案可见、原件/Take/Clip不变、整批冲突、原id重放、不同内容同id拒绝、字段ABA/未涉及字段保留、viewer/撤权/归档。
2. **集合全链**：v1旧样例roundtrip、v2素材成员与放回画布拒绝、批量原子性、成员ABA、复制方案与merge、旧包/新包导入导出及错误kind拒绝。未完成这一单元，批量“集合”入口不发布假功能。
3. **导入批次**：全manifest、目录路径、hash/uploadId恢复、已有/本批重复决策、逐项失败。100项混合文件应含同名异字节、异名同字节、重复路径、unsupported、部分失败；注入refresh/断线/complete回执丢失，证明每个有效upload只有一次登记。
4. **批准UI接线与实机**：desktop-v3编辑态只覆盖本地规则；最终server review需逐项名称/标签/用途/集合增删，改变勾选/顺序/规则后原preview立即失效。390长列表/输入/44px/焦点/安全区，隐藏选中范围，关闭保存草稿、重新进入、未知结果只读核验、撤销冲突均实拍和持久结果审计。

最终证据分别记录模型调用0、测试夹具归档、临时成员停用、原件SHA与Take/Clip/BoardItem前后不变、实际domain command回执。异常通过轮与失败轮都保留，不用生成图或前端状态替代持久化验证。
