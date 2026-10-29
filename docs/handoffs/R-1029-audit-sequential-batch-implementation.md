# 10-29审计实施：确认总额的有限顺序图片批次

2026-10-29，承接审计 F-011 与用户「同一批次先确认总额上限后运行」。普通同卡 2–4 张图片复用原 image-batch 全批准入，不把全局自动准备偏好变成无限派发，也不自动采用结果。

## 系统接入

现有图片批次已具备完整报价确认、不可变请求摘要、整批容量准入、原 Run / OperationID、逐项 Meter 和本机 IndexedDB 日志。本轮只增加可选 `executionPolicy: "sequential-v1"`，保存在原请求和每个私有子任务绑定的 JSONB 中；不需要新迁移。顺序与总额都进入原请求摘要，不能用同一 batchId 改回另一种执行顺序或报价。

新页面通过 `ProjectProduction.launch` 创建的 2–4 张批次明确使用该策略。原普通确认弹窗先重新取得完整总报价并由用户确认；服务端逐项报价合计必须与 `expectedQuote` 完全相同。每个子任务继续受原冻结单价、模型配置指纹、原目标/参考/权限和数量预算约束。后续价目或模型改变时不换模型、不扩总额，停止后续。

`DispatchOnce` 仍只运送已提交的原 outbox 意图。新顺序批次下一子工作流在全部前序 Run 成功且原 Attempt 成功后才启动。首 Attempt 准入与最后一次实际供应商派发前，再核原批次 journal、全体前序成功与原应用积分已结算；不能靠直接调用 ExecuteStep 越序。

前序出现未知结果、失败、取消、暂停或其他停止状态时，只将没有任何 Attempt/hold、且原工作流从未交付的后序子任务标为取消并注明「未派发」，原 outbox 留下未派发停点，释放这些从未使用的容量。原未知 Attempt、provider receipt、积分 hold 和原容量保留；恢复只读原 batch/Run/OperationID，不能重新 POST 或新建 ID。即使晚到回执随后成功，已取消的后序不自动恢复。

旧批次省略策略字段，原正文/摘要与原并行语义保持。新字段拒绝 null、未知值、前后空格和另一种调度值。没有把已存在的旧批次重写成新顺序批次。

正式 OpenAPI 的 closed request 增加同一可选 enum，CLI/MCP `image-batches prepare/submit/get` 的 strict validator 保留它并固定在同一请求摘要中；unknown字段和其它调度值仍拒绝。新增 stdio MCP 测试在真实 HTTP 夹具中覆盖先报价、明确提交、失响保原 ID、GET 原批次。正式生成 OpenAPI/CLI catalog 后才能验该用例，旧 bundled schema 拒绝新字段的首红已保留。

## 验证与边界

本轮使用独立测试 PostgreSQL 的逐例临时 schema 和本机 loopback provider，不触共享业务库或真实供应商。

- 前端 `image-batch.test.ts` 86 项通过，包含新批次默认顺序、总报价与 policy 持久摘要、篡改/丢失策略拒收、旧正文恢复、失响只 GET、跨账号与多标签存储边界。
- PostgreSQL 三张原 Run 实际依次调用 loopback、原 Attempt/Run 双成功前不启动下一项、总账合计与批准上限一致；原 GET/replay 不增加请求。同号更换策略拒绝。
- 原第一项断线未知时后两项取消且没有 Attempt/hold/供应商请求，原未知 hold 和容量保持；再次执行原未知项不重发。
- 直接越序、前序暂停/取消/失败、无效策略与旧批并行兼容均有测试。最终完整结果由根集成回执补充。
- 撤权第一张实际成功之后，下一原工作流在权限检查拒绝、未产生第二次供应商请求，剩余第三张取消，PG 用例 exit 0（16.321s）。前两条成功/未知实际链重测 exit 0（22.228s）；DispatchOnce 旧最小 schema 与旧批/停止边界组合 exit 0（48.945s）。

首轮顺序测试有真实红：新前序结算查询把 UUID 账本 workspace_id 与 Runtime text workspace_id 直接比较，导致首项在写前被拒且 0 provider。已统一显式 text 比较并重跑成功/未知实际链；不隐去首红。

这是有限同卡图片批次。跨卡依赖编排、文字/语音/视频的无限循环、未确认新增批次、自动采用、未知自动重派不在本功能中。主站部署、商业模型品质与第二实体电脑仍需各自证据。
