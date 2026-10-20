# G02 执行桥锁顺序补充

状态：实施约束；替代 `slice2-execution-plan-v1.md` 第 5 节最后一段的“项目先于父 Invocation”。Migration 057 由 Root 授权预留。本补充不修改已封 G01、PF17 或旧普通 Production 行为。

## 实际调用路径

以下从 BE746 与 PF17 已封 755 源逐段读取，不把不同 profile 的条件分支误说成统一旧实现。

| 现有路径 | 已存在的锁/先后关系 | 新方法的约束 |
|---|---|---|
| `ProductionReconcile` / `ProductionFinish` / `ProductionChildFailed` | `lockProduction` 的 `production:<plan>` 事务 advisory lock 先于任务和子 Run 收尾；协调中会核当前项目、成员、源对象 | 新 profile 在这个父锁内分派，不从已经持有项目锁的调用反向进入协调器 |
| `ExecuteCreativeCommand` | 消息身份锁 → 父 Production → `creativeWriteAuthority` 的项目 SHARE、成员 SHARE → 任务/决定写入 | 新方法不获取 PF17 的消息锁；如将来组合，保持 PF17 消息锁为独立叶入口，不从方法动作持锁反向调用它 |
| `PrepareAttempt` 的普通 Production+PF17 分支 | `lockCreativeAttempt` 从持久任务查父计划，取 Production → 项目/成员；之后 memory project lock → Run UPDATE；最终再核源/决定 pin | 新方法增加同类独立 `lockStoryMethodAttempt`，依据持久 operation 关系取父锁及项目/成员，必须在 memory/Run 前完成 |
| `PrepareAttempt` 的 G01 分支 | `lockInvocationAttempt` 先父 Production；该 helper 本身不取项目锁，后续原方法守卫另核来源；G01 跳过隐式 memory | 不宣称原 G01 helper 已实现所有新锁层。新 domain profile 用自己的完整前置门禁，不改变旧 helper 的语义 |
| G06 `PrepareAttempt` / context compaction | 项目/成员 → memory project → Run；当前合同排除 Production 与 context policy 同时使用 | 新 domain child 不伪造 `ContextPolicy`。如果后续允许组合，须先修同一前置锁协议再开放，不能直接绕入此分支 |
| memory update/forget | 项目/成员 → memory project → memory row；forget 还更新相关 Run/Attempt 历史 | 新 domain 不在 Run 后再请求 memory 锁，也不增加隐式记忆。将来显式 pin 必须在 Run 前校验 |
| 旧 `Store.Execute` | 校验 → 项目 UPDATE → 成员 SHARE → 原 command identity → 资源及领域写入 | 无新 profile 的旧请求保持原顺序；不得令旧 generic 命令为检查新身份占用而获取 Production 锁 |
| slice1 `CaptureStoryMethodSource` | 项目 UPDATE → 当前成员/分支 → 独立 source identity → 只读 source rows | 此独立 proof 接口不获取父 Production。方法内使用同事务 resolver/固定 proof，不持项目锁再调用公开 capture 接口 |

关键源码见同目录 `slice2-lock-source-evidence-v1.json`，记录固定源路径、全文件 SHA 和实际语句行号。

## 新 profile 唯一顺序

**父 Production → 项目/成员/分支 → 安装/来源与方法 action identity → memory（仅明确需要时）→ 子 Run/command identity → 有序领域资源。**

同一事务只拥有一个父 Invocation。跨 Invocation 批量操作不在本次 API 中。组/条目锁在父锁内，不建立第二个独立协调锁。没有任何路径可以在项目、memory 或 Run 锁之后第一次请求父 Production 锁。

### 原命令事务桥

1. `ExecuteStoryMethodStep` 从持久的 method action/operation 关系获得父 ID，并核对 actor、四范围、原 canonical command；普通 HTTP body 不允许制造内部执行 context。
2. 在 `Store.Execute` 项目锁**之前**取得这个父 Production advisory lock。随后重新读原关系并验证当前 action/generation/source，不以早先无锁查出的信息代替事务内校验。
3. 进入现有项目 UPDATE、成员及 command identity 锁，执行原 type/原 payload。实际 changes、source lineage、method receipt 在同一事务落盘。
4. generic `/commands` 对同 command ID 的已保留 method operation 仅做占用检查，拒绝越入口写入；该检查不取父锁。双方都通过项目与 command identity 顺序序列化，因此不会形成旧项目 → 新父锁的环。
5. 如果 generic 请求在 method 保留身份前已提交，method 准入核到占用就耐久拒绝，不夺取旧命令。若 method 先保留，generic 随后拒绝；完整原 ID 恢复走专用 GET。

### 原 Run 桥及恢复

方法 Run 的首次登记、派发门禁、暂停/恢复、重做和异步收尾，均从持久 operation 找父计划，先父锁，再取项目/成员，最后 Run/Attempt。resume 原 Run 使用既有 Creative input 机制；不调用一个会先锁 Run 再反向找父计划的 generic wrapper。

provider HTTP/文件解码不在长事务内执行。先独立读取并验证实际字节，再在短事务中核 metadata/source/operation 未变化，登记固定结果。外部未知不得通过释放锁或新代次绕过。

## 必需回归

- method command 与原 generic command 同 ID 并发，最多一份成功事实；已拒绝身份也不可被旧入口复用。
- method command 与 ProductionReconcile/PrepareAttempt 并发，设置短 lock timeout；无死锁，源变化只有明确冲突。
- method attempt 与 memory forget/项目归档/成员撤权并发；不会在失效后新增 provider intent。
- pause/resume/迟到 Finish 与人审接收并发，原 Run 身份不变、已接收成果不可退回待审。
- 旧普通 Production、旧 Film、G01、PF17 的针对性回归；新 profile 以外原 bytes/行为不变。
