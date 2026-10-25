# R-1024-03：Runtime 依赖失败保留原操作身份

2026-10-25。原 `harness.writeError` 把没有业务类型的错误统一返回400，真实Brief/固定参考单连接池超时日志也出现此分类。超时、断连或提交响应丢失不能证明原写入未发生；旧客户端对5xx保留原编号待核，错误的400可能误导恢复判断。本轮没有观测到真实重复扣费，不把风险推断写成事故。

窄修复将context取消/超时、EOF、pgx事务关闭/提交回滚、pgconn连接关闭、数据库/连接/网络错误，以及gRPC/Temporal不可用等依赖故障返回503和`RUNTIME_UNAVAILABLE`。响应使用固定提示，不泄漏SQL、连接串或供应商详情。原明确业务400/401/403/409、原记录404及旧无类型输入校验保持原合同；不重试、不新建Run、不补结算或改变unknown身份。

原版本 `.local/runtime-dependency-status-red.jsonl` 的10个依赖子例实际失败；第一次修复后独立审查发现 `pgconn.ErrConnClosed` 不属于普通net.Error，再加直接及包裹两例得到实际红日志 `.local/runtime-closed-connection-red.jsonl`。补齐后 `.local/runtime-dependency-status-final.jsonl` **2顶层+14子例PASS、0skip/fail，终端exit0**。第二顶层逐一核六种既有业务分类。原失败日志保留。驱动自身关闭连接测试来自Rollback路径；没有把它当真实COMMIT丢响应故障注入，后者仍需另验。

仅Go httptest纯专项，无数据库/共享API/worker启动或外部模型。最终合包PG、合同、浏览器与Git交付由固定[R03执行交接](R-1024-03-unfinished-completion.md)分别记录。
