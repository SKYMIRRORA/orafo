# 原子时间线编辑

`timeline.edit` 使用现有 CommandEnvelope。`scope.entityIds` 与 `scope.usageIds` 指明受影响的创意对象及现有 Clip 使用位置；`expectedRevisions` 固定这些 Clip 和涉及轨道的版本。`timelineEditContext()` 从提交前的快照计算此范围。拖动开始时冻结快照，松手提交一次，取消不提交。

| operation | payload 其余字段 | 语义 |
|---|---|---|
| split | usageId, atTick | 左段保留 usageId，右段 ID 从 commandId 和原 usageId 稳定派生；两个记录原子提交 |
| trim | usageId, startTick, endTick | 调整时间线两端，同时按有理速度调整源入点；源素材允许时可向外延展 |
| slip | usageId, sourceInTick | 只换源范围，保留时间线起点和时长 |
| move | usageId, startTick, trackId? | 移动当前使用，保留源入点与时长 |
| delete | usageId | 移除当前使用，保留其余时间位置与源对象 |
| rippleDelete | startTick, endTick, trackIds | 对指定轨道删除范围并前移后续片段；跨范围片段修剪或拆分 |
| insert | clip | 插入新使用，拆分跨插入点片段并推后同轨后续 |
| overwrite | clip | 用新使用覆盖相交范围，保留范围之外片段与后续时间位置 |

`clip` 是 `TimelineClipInput` 的有限字段集合，不包含 revision 或领域外的 UI 状态。当前后端采用每秒 1000 tick；有理速度分子分母为正整数。新切口必须精确落在整数源 tick，不用四舍五入偷偷改变源映射。服务重新校验探测得到的源时长、Track 类型、锁定状态、相邻重叠以及每个受影响使用的版本。

`track.update` 接受 `{id, locked?, muted?}` 并要求轨道版本。`caption.delete` 接受 `{id}` 并要求字幕版本。字幕时间修正仍通过 `caption.upsert`，不会剪掉媒体。

所有编辑写入同一数据库事务与同一个操作历史。条件撤销按字段检查，保留无关音量修改；后续锁轨或原位置的新片段阻止撤销。只还原源素材对应关系的撤销不把既有重叠误判成新覆盖。

## 验证与边界

- `backend/internal/data/timeline_edit_test.go` 使用真实 PostgreSQL，覆盖六动作、拆分幂等、源范围、非整数切口、缺失 scope/revision、锁轨、晚到邻居和字段安全撤销。此处媒体元数据明确为测试夹具。
- `packages/timeline-core/test/timeline.test.ts` 覆盖纯函数范围、精确源映射、吸附与最小提交范围。
- `scripts/e2e-timeline-edit.mjs` 使用 Playwright、真实上传的本地合成 8 秒 MP4、API 与数据库，生成独立 `[验收]` 项目。实际执行结果另见 `evidence/latest-timeline-e2e.json`。

该增量不包含关键帧曲线编辑、复杂转场、嵌套序列、专业音频处理和文字驱动剪辑；这些条款继续保留在全量需求矩阵，不能用本次剪辑基础语义代替验收。
