# 结构化剧本与镜头覆盖

2026-09-16。当前为手动结构化、覆盖与补镜流程，不宣称整个 PF07 完成。

## 入口与保存

剧本对象进入聚焦编辑后，可将现有正文保留为原文块，或预览 Fountain 的明确语法子集；用户核对后点击“建立结构化稿”。原始 content、原始富文本 JSON、原实体修订和正文 SHA-256 一起保存。未知语法保持 raw，不按中文姓名猜人物，不自动创建人物实体。

迁移为 `backend/migrations/023_script_coverage.sql`。`script_documents` 以整个结构聚合做 CAS；场次、块、要求、关联与人工证据仍各有稳定 UUID。`script_revisions` 保存不可变修订。没有按数组序号、场号、镜号重建身份。

结构稿开启后，旧 `entity.update` 不能改其正文或富文本结构。标题等不相关字段可照常修改。保存脚本只更新结构及 content 投影，不更新 Shot、Take.selected、Clip 或 Sequence。涉及正文的旧撤销也不能破坏结构与投影一致性。

## 命令

统一走 `/projects/{projectID}/commands`，使用已认证用户、工作区/项目/分支 scope、UUID commandId、expectedRevisions 与服务端当前成员权限。相同 ID 的重复命令返回原回执；相同 ID 不同内容拒绝。

| 命令 | 关键 payload | 额外 CAS |
|---|---|---|
| `script.initialize` | id, entityId, blocks, scenes | 原实体 revision |
| `script.save` | id, blocks, scenes | 结构稿及正文实体 revision |
| `coverage.requirement.upsert` | id, requirementId, text, blockId, start, end, disposition, reason | 结构稿 revision |
| `coverage.link.upsert` | id, linkId, requirementId, targetEntityId, takeId；解除用 remove=true | 结构稿 revision |
| `coverage.confirm` | id, linkId, reason | 结构稿、目标实体及固定 Take revision；scope 含目标实体 |
| `script.shots.propose` | id, proposalId, requirementId, title, description, durationSeconds | 结构稿 revision |
| `script.shots.apply` | id, proposalId, confirmed=true | 结构稿 revision |

正文块保存时由服务器分配 contentRevision。场号或顺序变化保留内容修订；正文、角色/场次语义变化增加修订。场次标题/地点变更也让本场次来源待复核。已删除的块 ID 不可复用。删除块不会抹掉覆盖证据。

覆盖锚点保存 block UUID、blockContentRevision、scriptRevision、Unicode scalar 左闭右开区间、quote/SHA；新锚点还保存 sourceScriptId/sourceBranchId 与整块 SHA。JS 选择位置显式从 UTF-16 换成 Unicode scalar。不得把未保存草稿当成覆盖来源。

## 状态与人工证据

快照的 `scripts[].coverageStates` 由服务端实时计算。planning、material、review、sourceCurrent 与 brokenLinks 独立。已生成或已关联不等于人工确认。人工确认固定关联修订、要求修订、源锚、具体 Take/Asset/hash、当时采用的 Take、确认人及理由。

关联改变、相关原文变化、采用改变、素材缺失或目标被删都会重新暴露待复核/断链；一项确认不会推广到其他要求。一个镜头可关联多个要求。故意省略与退役有独立理由，不记为人工覆盖。

补镜提案先独立保存。应用前用户核对内容并勾选新增；一次事务只新建一个 Shot、一个 BoardItem 和一条覆盖关联。目标 ID 在提案中固定。重试不重复新建，也不会制作图片或改已有媒体。

## 读取、断线与权限

- `POST /projects/{projectID}/scripts/parse` 仅返回未保存解析候选，支持明确场次、强制动作/人物/转场及人物后的对白/括注；不支持的扩展保留原文。
- `GET /projects/{projectID}/scripts/{scriptID}/revisions/{revision}?branchId=...` 读取当前项目内的固定历史。
- `GET /projects/{projectID}/scripts/commands/{commandID}?branchId=...` 只查原回执，不派发命令。404 表示尚无记录，不证明请求未到达。
- 本机草稿与待核验操作按用户/工作区/项目/分支/对象隔离。刷新保留原 CAS 基线，重连不自动提交或重基。回执未知先 GET 核验，也可由有写权限者明确重试同一 commandId。
- 只读和归档项目可查看原稿、覆盖、历史及 GET 回执；服务器拒绝写入。

## 可移植性与边界

Fork/merge/项目包包含结构稿，并重映射实体、Take、Asset 等跨资源引用；块/场次等 UUID 是文档内身份。人工确认随来源保留并标待本分支核对。项目导入保留脚本修订数，避免旧锚点与未来新修订撞号。项目包审计包含不可变 scriptRevisions；原历史不在接收项目时，历史接口明确不可用，保留的原文片段仍可见，不借新历史冒充。

尚未覆盖：直接选择 TXT/Fountain 文件的导入对照、外部修订逐块匹配、全文 Fountain 导出、显式拆分/合并及 lineage UI、自动多镜拆解/批量提案、Clip 源时间范围级覆盖、项目包来源审计历史的跨命名空间阅读、复杂多分支选择性合并的完整浏览器覆盖。当前聚合 JSON 对超大剧本没有细粒度并发编辑优化。

验收见 `evidence/script-coverage/README.md`；设计研究与图审见 `design/script-coverage-review.md`。
