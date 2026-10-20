# v2 素材集合管理事务补充提案

2026-09-21，Entity只读核对。Root已批准方案级scope、成员精确撤销与管理revision条件逆操作方向，并批准本文事务补充提案，授权独立后端文件、commands分发/整笔v2通用undo拒绝钩子及receipt列表；记录时刻2026-09-21 15:36:02 UTC+8。没有申请迁移，OpenAPI共享改动需等Root分配，Workbench仍由Root持有。预览在事务快照读取，执行在当前事务重算digest及revision守卫，不信任客户端摘要。当前下文仍是合同与待执行验收清单，不表示实现已完成。

## 现有命令继续复用

`collection.create` 创建空v2集合；`collection.save` 保存名称/说明或独立顺序草稿，沿用固定collectionId和expectedRevisions；`collection.archive` 明确归档/恢复。成员增删继续走 `assetMetadata.organize` 与 `assetMetadata.undo` 的精确批次，不用一份definition覆盖代替它。

名字/说明保存与排序保存各自是一笔命令，不同模式不能夹带另一份本机草稿。预览复用现有POST `/collections/preview`（只计算、无领域写），服务端返回真实基线/definition/resolution；提交固定完整正文并使用基线revision，任一草稿改变立即失效。当前端展示新名字/说明及完整顺序后，另一个客户端的修改必须在CAS处拒绝。既有成员缺失引用的服务端行为与guard需单独核对，不以UI隐藏成员绕过。

当前 `Collections` 返回全部v1/v2及归档定义，所以本轮UI可以用完整响应长度显示100总配额，不能按v2筛选后长度显示。可增加明确总数/capability字段方便调用方，但不需要新表。

## 建议仅新增一种领域命令

**`collection.undo`**，payload `{commandId, digest}`，schemaVersion1。命令指向本人在同workspace/project/branch的原v2管理命令，expectedRevisions包含该集合当前revision。只接受已提交且未撤销的 `collection.save` 或 `collection.archive`，原变更必须仅涉及一个v2 creativeCollection且有before/after；拒绝 `collection.create` 的硬删除逆操作、v1、成员整理批次及撤销命令再次撤销。

事务内沿用 `Store.Execute` 的项目锁/当前membership复核/归档项目禁写，另锁原commands行并读取当前集合。当前collection revision必须**等于原change.After.revision**，且与客户端预览基线相同。不能只比较当前值等于原after，否则“先改再改回”的ABA可以旁路。通过后严格恢复该次管理改动前的definition/status，用 `x.update` 产生更高revision；不覆盖其他集合、AssetMetadata、原件或引用。所有guard/member-version钩子仍执行，原commands.undone_by与新command/result/event在同一事务提交。

管理save历史中若意外包含成员增删，建议只读展示为旧直接集合保存，当前管理撤销拒绝并给出可读原因，避免与专属成员精确撤销混淆。排序会更新现有成员代次/邻接保护，使此前有序成员撤销按既有精确规则冲突，必须用实际测试证明。

创建后不使用走“归档集合”，保持身份、成员与历史。归档的显式“恢复集合”是基于当前revision的新命令，不伪装为撤销一个可能已经过时的旧归档命令。

## 通用undo不能成为旁路

在 `undoCommand` 解码原changes后、`x.undo=true`及任何写入前，识别任一before/after为version2/memberKind asset的creativeCollection。对此类 `collection.*` 历史直接返回专属错误 `asset_collection_undo_required`，指导使用集合管理的条件撤销预览；创建则明确使用归档。保持已有assetMetadata专属拒绝及v1旧undo行为。

不能只按原command.type的新名字拦截：已存在的v2 `collection.save/create/archive` 历史也必须覆盖。若一个旧命令混入多个资源，只要包含v2集合即拒绝整笔通用undo，不执行前半部分。新增 `collection.undo` 本身也禁止通过通用undo回滚。禁止在未知GET404后补发command.undo或collection.undo。

## 建议新增的只读查询

- `GET /projects/{project}/collections/{collection}/history?branchId=...&cursor=...`：可分页管理历史（create/save/archive/undo）、原commandId、actor、collection后revision、实际before/after摘要、undoneBy；从commands现有changes/result读取，无迁移。成员批次来源指向既有素材整理记录，不能混称两种撤销保证。实际权限遵守CheckProject，同scope，不展示别项目记录。
- `GET /projects/{project}/collections/{collection}/undo-preview?branchId=...&commandId=...`：只读取得当前集合、原变更前后值、currentRevision/originalAfterRevision、canUndo与明确冲突、digest。事务RepeatableRead读快照；digest绑定workspace/project/branch/原command/collection/当前revision/反向内容/undoneBy。viewer/归档可读自己合法历史，不因此允许提交；撤权仍拒绝读取。
- 既有 `GET /collections/commands/{commandId}` 增加 `collection.undo` 类型，继续GET-only核验。若receipt承载当前用户以外的合法项目历史，保持已有权限合同，不靠前端隐瞒权限。

以上接口可拆到新data/httpapi文件；确需修改commands分发、undo钩子、receipt允许列表及OpenAPI的共享点，Root分配归属后再动。

## 必要PG/HTTP与浏览器验收

1. 名称/说明保存、排序保存后立即撤销，恢复原值且revision上升；归档恢复同ID/成员/顺序。
2. 原after revision为8，随后名称改到9再改回10，撤销原命令仍冲突；其他后续集合写也保守拒绝，明确不覆盖。
3. 伪造digest、跨branch/项目、他人原command、已undone、无当前读权/当前写权、归档项目均拒绝且无部分变化。
4. 新undo成功丢回包→GET200恢复；未知GET404保持同identity/body且0POST；晚到旧GET不清新draft；刷新、viewer、撤权都保留边界。
5. 通用command.undo对旧v2 create/save/archive、混合changes、新collection.undo都拒绝；v1回归沿用旧行为。
6. batch加A→另一人加B→精确撤A保留B；A移除重加或相关排序后冲突；新管理排序/撤销也不能倒退成员代次掩盖ABA。
7. 名称/排序/归档并发CAS、取消/关闭等待后不追加POST、100混合v1/v2/归档集合计数、v2不能place；原件/Take/Entity/BoardItem/Clip前后保持。

这是实现与测试计划，没有执行结果。图稿通过不代表事务实现或生产验证通过。
