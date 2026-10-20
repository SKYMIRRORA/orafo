# 独立图像编辑上下文隔离增补

基于已封 implementation-v2 与 backend v1，只调整新编辑计划的 Activity 编译分支及相应测试。旧供应商编辑、普通创作记忆、其他方法和所有回执格式不变。

Root 复核指出原实现虽在派发前替换 prompt，但仍先执行普通记忆检索。真实 PostgreSQL 反例已证明：无关的两条冲突偏好会令纯局部编辑返回 MEMORY_NEW_RUN_REQUIRED，尽管这些记忆不会发给图像服务。记录在 linux-context-red-v2，未删除。第一次尝试缺少测试 Authorize 函数，返回 AUTH_REVOKED；那份测试错误也保留，不用它冒充产品问题证据。

新 providerPlan 分支现在在普通检索、Compile、追加历史之前构造唯一的原作者 goal 和来源映射。没有读取、编译或丢弃无关记忆。原项目授权、固定 source/mask、截止时间、预算、原 Attempt 恢复和最终事务门禁照常执行。

受限 POST 严格禁止 skillRef、Method、Prompt 等额外字段，真实 HTTP 反例返回 400，原 ID 查询仍为 not_found。服务器构造的 Run 不含 SkillRef、Method、Brief 或 ContextPolicy。独立编辑配置优先级也在 Activity 显式保留，不被普通图像方法配置覆盖。

MethodConfigurationID 是原有事务守卫字段，标记 json:"-"，不是持久化列。真正保存于 Attempt 的原件是 Request.ImageEdit.ProviderPlan。PrepareAttempt 在同一事务验证二者相等；测试检查持久计划与原准入 exact，并验证没有为该 Run 生成无关 MemoryRetrieval。linux-final-v2 的一项测试曾误读临时字段，实际 mock POST 和其余 37 项已通过；最后只纠正测试读法，不更改生产实现。

最终后端测试范围和数值以 handoff-v2 引用的 validation-v2 为准；前端仍引用不可变的 frontend-owned-v1（52 项和 TypeScript 通过）。前端 wire 是 backend v1 的真实 PG/HTTP 输出，v2 没有修改这些 schema 或 canonical 字节规则。
