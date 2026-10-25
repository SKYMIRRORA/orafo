# R-1020-35 个人智能体免费生命周期收口

2026-10-25，基线 `54a52319`，独立分支 `codex/personal-memory-closure-20261025`。承接总交接第 5 项；当前两批分别提交，不能以第一批称关闭/刷新后的未知 CRUD 已恢复。

## 第一批：提示与免费生命周期

个人记忆属于当前账号/工作室私有 authoring 数据。复用原 084 资料、记忆和 mutation digest 表及自然语句审阅入口，当前读取交给个人档案/下一轮检索说明；Runtime 和收费任务不写回这些资料。

- 修复真实普通 App 红例：同链启用的业务 409 没有 `currentRevision`，此前却显示“在别处更新”。只有实际安全整数 `currentRevision > 0` 才提示版本变化；同链/同范围拒绝按固定安全文案说明，未知诊断不回显。
- 读取失败与写入被拒分开。已读成功的档案不会因写入冲突变成未读；写入成功但随后 GET503 仍保留成功提示，当前读取标“待读取”，不显示可检索结论。显式刷新只读不再提交。
- 新真实 PG/HTTP 账号链覆盖新增、更正、停用/启用、同链业务冲突与实际 CAS 区别、遗忘清文、原创建回放不复活旧正文、同工作室 B 隔离和刷新。四张运行/费用表均 0。

实际隔离验证（非共享部署或真实模型读取质量）：

- 独占 PG55440 `orafo_root_final`，`go test -work -p 1 -parallel 1`，原四生命周期、上下文单连接、HTTP 新整链及两个本地 fake harness 编译/撤回专项：7 顶层 + 10 子例全 PASS，0 skip，实际 exit0。`.local/personal-memory/go-stage1.json` SHA256 `e79603488a0cfc31a122038abe93499356a13081621e034f9d7d26cc4fbb7590`。
- 三文件前端单元 28 PASS；整仓 TypeScript 与普通 App test-mode Vite 构建 exit0。
- 静态普通 App / httproute 明确夹具，5297、API target1、禁自动登录、headless Edge；7 UI 全 PASS，1280/390/320 自然记住→更正审阅→返回/取消→更正→遗忘→刷新，以及 A→B 迟到读取/写入和成功写入后读取503。只允许预期 private CRUD/草稿写；无 Runtime/provider/quote/采用。最终日志 `.local/personal-memory/ui-stage1-rerun.log` SHA256 `548bb6959e511333462d9b21d65ba65e5aeab4cd36b6de92133c505e293de377`。
- 原同链 UI 红例保 `.local/personal-memory/hints-before.log` / `results-before`；首轮夹具 4pass/3fail（notice 选择器/手机侧栏未展开）及中止的错误入口夹具日志均保，不冒充产品失败或最终通过。

没有启动 API/worker、供应商或用户浏览器，没有改现有迁移/模型价目/Run/unknown。关闭检索的实际编译使用本地 fake Gateway 专项；不声称模型实际读取或内容质量已获用户认可。

## 第二批：原编号持久恢复（待本批另交）

原 UI 仅组件内保 pending；关闭/刷新丢失原 CRUD messageID 的反例与修复仍待第二批。方案限定 private CRUD/profile，复用已核 cache namespace 和完整 access key，POST 前成功存最小元数据（无记忆/偏好正文）。原操作恢复只 GET 原编号；404/503 保 ID，不换号重派；遗忘后回执不返回旧或当前正文。新 GET 源合同由根代理统一生成，未因此放开运行任务恢复或付费。
