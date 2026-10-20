# 文字剪辑：转录到独立粗剪范围

## 实际范围

从一份已校正、固定源的转录选择句段，调整顺序和精确整数毫秒切口；先保存可编辑提案，再预览源时间到输出时间映射，试听、核对后显式应用。应用在当前分支新增一条独立轨道及关联字幕。媒体播放速度为 1/1；没有重新合成音频、模型调用或另建渲染器。

该范围推进主文 PF13.3/PX13 与工具深设计 CV11/CV23 的纸上剪辑路径。当前完整目标区间必须与原时间线 Clip/字幕错开。尚未实现替换既有单一使用范围、语义 ripple、带绑定策略的 B-roll 跟随、多源纸剪或多序列目标。既有轨道不会被静音、移动或删除。已有渲染/导出会渲染实际整条时间线；这里不冒充独立范围成片导出。

## 数据与命令

- migration024 `paper_edits`：稳定 ID、transcript ID/修订、固定 source、当时转录文档、specification、状态和实际 appliedPlan。
- `paperEdit.save`：`{id, transcriptId, specification, rebase?}`；specification 为 `{schemaVersion:1,name,startTick,entries:[{id,segmentId,sourceStartTick,sourceEndTick}]}`。源转录及已有提案必须 CAS。来源改动后需要显式 rebase；已应用提案不可覆盖。
- `GET /projects/{projectID}/paper-edits?branchId=&transcriptId=`：成员作用域中的保存提案。
- `POST /projects/{projectID}/paper-edits/{proposalID}/preview`，body `{branchId}`：只读一致快照，物理原件 Resolve+SHA 校验，返回 plan、expectedRevisions 和 digest。源范围、输出范围、关联字幕、上下文与各项待确认提示均来自后端，不模拟渲染。
- `paperEdit.apply`：`{id,previewDigest,acknowledgedDiagnosticIds}`。在项目锁内核验 project、proposal、transcript、entity、Take CAS、源身份、时间边界及空闲目标区间。所有非阻断诊断均须确认。新轨道、每个稳定 usage、每条 source-anchored caption 及提案应用回执同事务。

源时间均为不可变原文件的1000 ticks/s。速度固定1/1，输出时间通过整数累加获得；字幕复用已有有理数映射并向源区间内取整。裁到句段边界时保留完整校正文案并要求明确核对，不能假称自动完成字级重对齐。相交源句段的提示基于真实时间相交，不能凭未知置信度宣称检测到重叠讲话。

## 权限、冲突与恢复

普通提案保存不需时间线租约；实际应用由现有 actual-changes guard 要求当前分支时间线租约。事务内再次检查成员权限与项目状态。相同命令 ID 重试只返回原回执，另一 ID 不能再次应用同一提案。

UI 先持久化待提交命令身份再发送；未知回执保留原命令并禁重复操作。重试403/401不能证明此前提交未发生。恢复权限后仍核验原 ID。查看最新资料不重置输入或旧基线；提案 CAS 与来源 rebase 均有显式核对动作。

原子撤销删除本次新轨道、媒体和字幕并恢复提案草稿。对生成片段有后续手工改动时拒绝撤销；无关原使用的修改保留。轨道在同事务撤销时已移除，undo guard 仍通过删除前的实际状态检查锁定。

## 分支与项目包

Snapshot携带 `paperEdits`。分支/ZIP 映射 transcript/source/entity/Take、track、usageIds、captionIds 和 sourceAnchor.paperEditId；自然文字中的 UUID 不替换。导入保留历史 appliedPlan，不产生新的应用或审核决定；旧命令不冒充接收项目中可撤销的本地命令。草稿随导入转录的本地修订和未确认身份重新核对。

## 验证与证据

- `internal/data/paper_edit_test.go`：真实隔离 PostgreSQL schema，原子应用、lease、幂等、时间、CAS、权限、来源修订、原素材/两使用不变、可逆操作、后续修改拒绝覆盖、分支/ZIP。
- 原 `TestTimelineAtomicSplitReplayAndFieldSafeUndo`、锁轨/邻居 Undo 和转录回归随同通过。
- `evidence/paper-edit/result.json`：实际 native UI/API/PG/WAV 的主流程；转录是明确人工标注测试夹具，无 ASR 请求。
- `evidence/paper-edit/supplemental.json`：两个真实成员，提案/源变化、真实提交丢回执及权限变化。仅丢弃实际提交后的网络响应，不模拟服务器成功。

- `evidence/paper-edit/final-visual.json` 与 `receipt-wording.json`：390应用按钮可达、嵌套Escape、未知回执文案与恢复权限同ID核验。

设计审批见 `design/paper-edit-review.md`。项目和临时成员均在验证后归档/停用；历史失败尝试保留并注明修复范围。
