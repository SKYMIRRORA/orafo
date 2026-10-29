# R-1016-07 参数台持久观测

## 任务与来源

| 字段 | 本轮记录 |
| --- | --- |
| 需求 | 总交接第20项；R-1016-07 参数台的队列耗时、单次费用、worker 心跳与备份时点；权限沿 R-1023-09 的显式开发者中心，普通owner/editor不自动获权。 |
| 现行授权 | 用户“请把所有任务完成 优化到最好 你全权处理”“继续”；根代理已审阅具体方案，授权本轮源码/测试/合同声明/固定交接，新增迁移133。不得启动 API/worker 或主数据写入；费用只读原账本，unknown 保原ID，不重试/结算/篡改。 |
| 工作树 | `console-observations/orafo`，分支 `codex/console-observations-20261025`，基线 `10c9a587`。2026-10-25，America/Los_Angeles。 |
| 分工 | 子任务提交后根代理 cherry-pick 并统一生成合同、六账、OpenWolf和推送；本树不改全局台账，不接管原共享工作树，不独立推主线。 |
| 当前档位 | 有边界：新增源码/真实隔离PG/HTTP handler与前端函数验证完成；未共享部署、未实际启动通用worker采样、未用户浏览器或视觉评阅。备份回执未接入仍为未知。 |

## 系统关联

| 六项检查 | 实际接线 |
| --- | --- |
| 用处 | 开发者查看原运行首次等待、原尝试费用和进程采样，避免靠更新时间猜派发、把预记额度当结算、从过期心跳断言进程死亡。 |
| 位置与能力 | 复用开发者中心参数台的运维页与原查询原任务入口；新增持久观测段落。模型资料页不混审批或密钥操作。 |
| 上游 | 原 `runtime_runs`/`runtime_events`/`runtime_attempts`、`billing_holds`；通用worker所有实际Start成功后才记ready，固定本进程instanceId每15秒尝试采样。无可证明的备份回执不填时点。 |
| 下游 | `GET /api/v1/developer/console/observations` 的显式只读DTO及参数台；最多100个本人原运行、1000个原尝试、100个最近通用worker记录。没有内容、请求、prompt render、原错误正文、供应商票据、host/PID/env或凭据。 |
| 接入 | allowlist+cookie-only，匿名/普通owner/editor/bearer拒绝；当前workspace+actor的成员行在读取事务中重新核并持FOR SHARE至读取结束，不借跨账号/跨工作室查询。133新表归system plane，不进入项目快照/复制；旧运行/事件/费用仍在各原平面。 |
| 验收 | 实际handler读取固定隔离Run及原费分录，核5秒首次事件等待、仍queued和无事件unknown；对比完整Run/attempt/hold JSON读取前后相同；采样过期/未来/终止与读取失败分别核对。 |

## 数据与语义

- 队列仅使用 `run.state_changed` 的首个 `to=running` 真实事件，计算从 Run 创建到该事件的首次等待，不代表供应商延迟或全量耗时分布。仍queued且无事件显示截至服务器采样时已等待；已进入其他状态却没有事件的旧运行显示unknown，不用updated_at填空。
- 费用按原 `operation_id` 与同workspace的 `billing_holds` 精确关联；只展示原reserved/settled/status/price_version/SKU，不调用 Meter 写入口。金额用十进制整数字符串保持超过2^53的精度；无分录/null显示未记录，不伪造0或“已结清”。held、settled、released只是原积分账本状态，不证明供应商最终账单。当前范围只包含可映射到原Runtime尝试的分录，不冒称直达ASR/dictation或孤立hold的全量费用。
- Store层统一3秒context预算包括成员锁等待、运行/尝试/心跳全部查询；超过预算或表不可读返回503，不把空成功当作无数据。API明确 `coverage=bounded_sample`，100 Run/1000 attempts/100 worker均是查询LIMIT，未对原大表做无界JSON行聚合；UI不称全量记录或费用总额，样本内未读到分录仍是未知。首次running事件从该Run完整事件范围取min，不从某段分页事件猜首次。真实无权限仍拒绝。
- migration `133_console_observations.sql` 只有 `console_worker_heartbeats` 与最近采样索引。每次通用worker进程随机生成固定UUID，队列集合固定；starting/ready/startup_failed/stopped均是实际写入结果，旧终止instance不可复活或换队列。startedAt是首次成功持久采样起点，不证明操作系统启动时刻。
- 所有配置worker.Start成功后才调用ready。部分Start失败记startup_failed后沿原启动失败退出；正常退出先停心跳循环、等待各已启动worker.Stop返回，最后才尝试写stopped。采集写失败最多等待1秒并只记不含秘密的提示，不阻断业务任务，也不把失败写入当成成功停止。
- API每次给serverObservedAt与60秒过期规则；页面用服务器采样时差加请求开始后的单调经过时间，每10秒重新计算。传输时间不延长有效窗；原先来自未来的异常采样一直unknown。过期保持原“曾记录就绪”等历史状态，当前状态unknown，不诊断死亡。GET失败不回填旧成功，页面明确未知。
- 只覆盖本批通用worker采集；独立专用worker未接采样时未知，健康/Temporal接口应答不等于worker已开始执行。现有“可接制作”提示已补该区别。
- 实查 `cmd/backup-assets` 会逐原件核hash/size，但没有可给参数台认定数据库与素材完整备份完成的统一持久回执。因此API `backupStatus=uncollected`、页面备份时点未知；不读目录mtime、不造调度、不发起恢复。存储分层及真正备份管理不因本批上调。

## 验证与证据

证据仅在本机 `.local/console-observations/`，不入Git。独占 `orafo-console-observations-pg`、127.0.0.1:55442、max_locks_per_transaction=512；没有改原/共享PG配置。真实测试用随机schema并清理，未启API监听、Temporal worker或供应商。

| 操作 | 实际结果 |
| --- | --- |
| Go `go test -work -json -p 1 -parallel 1 -count 1 ./internal/httpapi ./internal/data ./cmd/worker -run 'TestConsoleObservations|TestOperatorModelsAndWorkspaceReference'` | 5顶层例通过、无skip/fail、exit0；最后补预算/有界覆盖回执 `coverage-final.jsonl`、stderr。HTTP2、数据平面1、worker采集生命周期2。仅编译和fake writer验证worker接线，不当真实Temporal进程已运行。 |
| 真实PG+HTTP | allowlist独立于owner/editor、匿名和已认证bearer拒绝；当前成员撤权拒绝；不可附加workspace查询参数。固定原5秒事件/queued/无事件unknown、4个原attempt含held/settled/released/unrecorded，原大金额9007199254740993不丢精度；读取前后完整Run/attempt/fee JSON相同。 |
| 持久心跳/读取预算 | 原队列不可换、原终止进程不可复活、启动失败不变ready；90秒旧采样标stale且原state不改，未来样本unknown；采集表不可读503，未以旧数据代当前结果。真实PG成员行锁阻塞时3秒截止后503，未伪报撤权或空成功；同MaxConns=1连接池在释放锁后再读200。源码停止顺序和fake writer验证停止不会提前登记。 |
| Web三文件 | `console-observations`、`platform-console`、`developer-navigation` 共16例通过；含页面停留后过期、未来采样不会靠时间经过变fresh、原held与精确金额不变、缺分录unknown。记录 `web-coverage-final.log`。 |
| 整仓类型与Vite | `npm run build`通过，保原chunk/dynamic import警告；记录 `build-coverage-final.log`。本轮没有用户浏览器或视觉验收。 |

## 接续与交付

交付SHA随提交消息给出，不为填写自身SHA改写历史。最终独占PG测试schema为0，核完整容器ID后停止，原/共享PG未改。根代理集成时保133顺序，统一生成OpenAPI/CLI/types与六账/OpenWolf。后续实际部署必须先含133；尚未采样/旧程序时不写ready，不拿隔离固定心跳当共享进程证据。备份须另接真实完成且核验过的receipt，权限、数据平面、费用只读和unknown原ID边界继续有效。

## 2026-10-25 普通 App 静态观测补验

本轮从根集成 `88d0cf45` 建独立 `console-observations-ui/orafo`，分支 `codex/console-observations-ui-20261025`。普通完整 App 以 mode=test、禁自动登录、API target=127.0.0.1:1 构建，独立静态预览5296；原用户Chrome、API/worker与5194/5288/5295不动。所有API及健康请求只允许明确GET夹具，未知API仍abort并计入unhandled，所有业务写入都阻止并记账；ActivityNotices新增的观测GET也有明确空样本回应，不全局忽略未处理请求。

真实Edge headless Playwright共5例通过、0重试、exit0：

- `#developer/console`在1280/390/320显示精确9007199254740993积分、超长原operationID、held/unknown与null结算、首次5秒等待/无事件unknown、future/stale心跳和有界样本说明；details展开、全文换行、页面及details无横溢。三图已本轮目视，仍不当用户视觉认可。
- 成功后刷新遇503，明确GET重试一次后显示不可读，原成功内容消失，不续旧成功；0写入、0未处理、0页面错误。
- 虚拟时钟推进后旧样本已过期，再刷新完全相同的旧serverObservedAt成功帧，严格750ms断言保持过期，不能等待它“再次过期”来伪称通过。
- A请求仍在传输时以真实storage会话通知→新账号GET切至B，同一页面文档内按产品实际回首页再打开参数台；B已显示后释放A晚回包，B不串A。
- A观测已完整收到、另一个原始健康GET尚在等待时切B；B完整读取后释放A聚合流程，旧A不能再发起B的审计读取，也不能把已完成A观测带入B。该反例覆盖HTTP单次代际保护以外的聚合边界，ActivityNotices同样复用受保护loader。

补验发现并最小修复两处：相同旧帧刷新原会重置单调时钟锚，短暂重获fresh；现按当前session代际保留一个server↔performance锚，同帧/倒退帧不续命，换账号重置且映射有界。另原聚合loader可能在A前段完成后续读B；现每次关键await后、后续读取前与最终返回前核原身份/代际，整组拒绝混合读取。未改后端、迁移、费用、worker或生成合同。

证据仅本机 `.local/console-observations-ui/`：`clock-strict-before.log`、`aggregate-before.log`保留修前实际失败；最初`first-ui.log`的cache/bootstrap未配置及账号切换正常回首页误断言保留，修的是明确夹具/测试流程而非放宽业务。`complete-ui.log`最终5例7.7秒；`unit-final.log`原三文件16专项通过，完整tsc与mode=test资源构建通过。最终静态预览由Playwright精确关闭，无5296监听。交付SHA由消息提供，六账/OpenWolf与统一生成合同仍由根代理处理。
