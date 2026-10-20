# 固定制作引用的明确停用补充

Root 已批准在现有 `reference-confirm` 操作复用 `reference.confirm` 的 `rejected` 决策，不新增操作种类。

输入仍为 `{id, decision}`，decision 仅允许 `confirmed` 或 `rejected`。目标必须为本制作对象的固定参考。停用前的完整预览须包含原 referenceBinding 的身份、原 spec 和变更后的 spec，明确显示原 `confirmed` 变为 `rejected`。实际命令保留原绑定、原 Take 和来源历史，不删除记录，也不自动停用其他参考。

原单命令事务、原语义回执与未知结果恢复约束不变。重新确认仍须通过原来源版本检查。单图生成不得静默省略其他 active include；用户明确停用旧人物 identity 后，可选择仍被确认的 firstFrame 继续制作。

针对验证使用真实私有 PostgreSQL 命令路径：两个 active include 明确拒绝，原 identity 的完整停用预览及回执可读，原引用记录保留，随后单一 firstFrame 解析通过。测试中的媒体为显式元数据 fixture，不宣称真实模型生成或成片质量。
