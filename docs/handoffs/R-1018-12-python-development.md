# R-1018-12 离线Python首批开发

2026-10-21，America/Los_Angeles。承接[研究交接](R-1018-12-sandbox-agent-research.md)。首批W0/W1/W2已实际接线并通过独立完整链，五档有边界；没有共享部署、收费或竞品胜出结论。

## 用户目标与分工

用户在研究轮后原话为「细化开发一遍」。根代理按上一轮建议推进W0/W1/W2，真实接入独立无网Python、现有检查范围说明、原任务及前端结果恢复；不是用户逐条选择profile/字段的原话。其余W3–W6继续按依赖后续实施，不以这一批冒充全平台完成。

根代理负责独立业务验收环境、端到端验证、集中记录和交接。数据面代理负责sandbox/sandboxd/deploy；业务后端代理负责harness/HTTP/工作流/迁移095/OpenAPI；前端代理负责Python入口/结果与旧检查恢复。共用wire由根代理协调，不改其它任务业务。

开始基线为master3084228c及既有未提交工作树；fetch成功，ff-only因同值MERGE_HEAD拒绝。保留他人合并和差异，不接管、不提交整个工作区。没有沿历史PID或地址假定服务还在。

## 本批接口与边界

- 新POST `/api/v1/runtime/sandbox/python-executions`，固定项目/分支、1–16个已登记媒体输入、用户代码及声明输出。
- 独立`python-offline-v1` daemon/profile/client/TLS身份。旧technical-inspect正文和媒体profile保持原意，缺环境不转宿主或旧profile执行。
- 代码与输入摘要、来源代次、声明输出在原Run绑定冻结；原operation去重、冲突、unknown查询和停止沿现有生命周期。
- 结果JSON、UTF8文本、PNG由独立导入器验证；报告/结果资源不创建Take、不自动采用、不写工程正文。
- 页面先持久请求身份，再明确提交；刷新只读找原Run。代码不由模型自由生成后自动执行；无收费模型调用。

本轮使用独立业务PG55444、namespace `orafo-sandbox-python-20261021`、API8798/Web5193与专用Linux runsc runner8812。Postgres/API/worker容器只有本轮owner标签，API/worker在专用Docker网络以TLS1.3+独立CA/客户端证书/token连接Python daemon。Windows Norton重签证书时保持拒绝，未关闭验证或改安全软件；没有注册全局Docker runtime。共享Temporal仅新增本轮namespace，没有重启或改配置。API/worker根只读，只有本轮assets目录可写；旧主PG/服务和其他任务环境未操作。

页面入口：小拍 → 任务 → “个人智能体本次范围”选择有已登记素材的项目 → 离线Python → 编写脚本。选择1–16项素材，核对源码/输出声明，勾选审阅后执行；完成后读取原任务结果，可下载JSON、UTF8文字、PNG和执行报告。修改代码/输入/输出会取消勾选，刷新需要重新选项目，已提交的原请求与结果保留。未提交草稿暂不跨compact/full实例保存。

## 实际结果

| 验证范围 | 实际结果与证据 |
| --- | --- |
| 真runsc Python | 9顶层/14含子例，0失败0跳过；实际UID65532/cap0、断网、输入/根只读、无宿主home/socket/凭据/shell/pip、report防伪、stdout/stderr截断、真实OOM与禁swap、取消子进程树、daemon强杀后watchdog及原ID恢复。原始JSONL在本机 `.local/sandbox-python-20261021/`。 |
| sandbox整包 | 19顶层/24含子例通过，另3项旧媒体真实运行测试缺旧profile明确跳过；不把跳过当当前媒体隔离通过。 |
| 后端相关四包 | data/harness/httpapi/workflows的38顶层/203含子例，0失败0跳过；冻结构建与回归回执在本机 `evidence/sandbox-python-backend-20261021/backend-receipt-v2.json`。 |
| 前端专项 | 2文件96项通过，0失败0跳过；含JSON对象字段顺序反例、数组顺序不变、持久失败零POST、丢响应原ID、权限拒绝隐藏结果、日志文字显示与附件字节核验。 |
| 真HTTP完整链 | 7组通过，24.64秒；真实登录/工程/合成PNG→Run→Temporal→mTLS→runsc→三输出独立SHA导入→资源回读；同ID并发/变参409、跨scope/旧code拒绝、实际running后Cancel且terminationProven、暂停后执行结束不发布/恢复同op单dispatch、来源撤回safeGET及全部4附件403三轮不复活。`evidence/sandbox-python-chain-20261021/python-chain-2026-10-21T23-08-28.160Z.json`。 |
| 实际Chrome | 从已审阅代码提交Run `16f78823-0f79-4874-adf0-82b089a651a9`；原op `aa7befce-0ab6-5ff2-8cb7-009b0d432796` 成功，dispatch1/providerAttempts0。重建修复后刷新只读恢复同Run，真实JSON/文字/PNG8×6/成功日志可见。下载按钮落盘164字节JSON，SHA `a6e13cbe41110ddc26efde5f3ac86c8db36087ed971a301fe9aeefbe90e09cdd` 与DB原附件一致；下载事件超时与Blob自动助手不支持的失败如实保留。`evidence/sandbox-python-chain-20261021/browser-root-receipt.json`。 |
| 资源构建与类型 | 短屏最终Vite2503模块通过，独立产物 `.local/sandbox-python-control-20261021/web-dist/`，不是共享主站。此前全量tsc曾被并行council版本/WorkspaceOverview错误阻断，最终当前树`tsc --noEmit --incremental false -p web/tsconfig.json`及短屏修改后的全量类型均exit0；他人修复自然落盘，未由本任务修改其源码。日志 `.local/sandbox-python-control-20261021/typecheck-root-final.log`、`.local/sandbox-python-web-20261021/short-screen-types.log`。 |
| 响应式与草稿 | 390×844/320×740完整工作区无外横溢；390×480曾因聊天输入栏挤压仅剩35px任务区，已最窄按短屏任务视图折叠同一输入DOM，compact阅读区35→202px，完整工作区93→264px，320×568任务区280px；项目范围与未发送草稿保持，390/320切回对话逐字相同且未发送。原Run只GET读三输出与日志，视口已恢复。 |

没有真实收费供应商请求：独立测试账户先被会员容量正确拒绝，随后仅在本轮PG配置developer测试会员与测试积分基线；之后billing grants/orders/holds/结算/provider_usage均不增加，providerAttempts0。工程Take、资产、实体和正文保持原值。

根代理最后补验公开mTLS探针自动冷构建：普通调用仍6秒、构建准备最多60秒、整链总120秒。用固定Go官方镜像digest自动生成探针后7组再次全部通过，24.515秒，`evidence/sandbox-python-chain-20261021/python-chain-2026-10-22T00-44-46.929Z.json`（UTC文件名，用户时区仍10月21日）；不重复相加成14组。

保留并修正两处真实失败：来源撤回附件原返回400，最窄资源分支改403；PG jsonb使输出对象字段换序，前端原JSON.stringify比较误拒同一原Run，已改逐字段/逐索引核对并先红后绿，没有新增Run替代。初次缺会员、cgroup根EBUSY、bzip2缺工具、测试PG锁槽53200、测试夹具错误等失败日志均保留，未降低判据。

精确版本：Python profile `35225326f2fb2687330476a25546120efc7337a92219267cc2eceb829f4e9089`；实际sandboxd/guest/当前源重编二进制SHA均 `78ad0f559f4846c13c608b041fcf7880b87c4658c9919b9b27d93f23a01af584`。API运行exe SHA `e69b92e050f3bbb1679e8880539792e25e13a6b729e5f171929a3e33968a1019`，worker `702c709d14d17819fe3ad071357cdda210a8da2f57dea4e7e0d55ff5b4d9c2e4`；最终chain实际读取/proc/1/exe核相等。后端focus与前端7源对当前源码零漂移，非全仓HEAD冻结。

OpenAPI新Python合同已生成并测过；冻结本全路由一致性被既有Drama八条未文档化路由阻断，最终当前树CLI目录检查又多了并行storage/files，共九条缺文档，不能称新CLI目录已经发布。研究24项E用例仍planned_not_run，不把本轮不同测试偷换成全部E用例通过；W3持久工作区/检查点、W4联网浏览、W5完整编排/总预算、W6外部动作仍只定规则。失败Python只返回通用安全错误，尚无失败日志报告。

## 交付与下一步

源码入口为 `backend/internal/sandbox/python*.go`、`backend/internal/harness/sandbox_*.go`、迁移095、`web/components/assistant/python-execution.tsx`、`web/lib/orafo/python-execution.ts`；旧检查恢复/范围也在原sandbox-inspection中修正。部署与可复跑条件见[Python部署说明](../../deploy/sandbox/PYTHON.md)，业务环境和实链脚本分别为 `scripts/sandbox-python-test-env.mjs`、`scripts/verify-sandbox-python-chain.mjs`，只读mTLS探针源码已入 `scripts/lib/sandbox-python-operation-probe.go`。证书、token、私密账户、二进制、数据库和证据均不随源码提交。

最后独立审查还修正辅助脚本：启动/重启之前先只读核TLS身份、二进制摘要与冻结迁移；实测缺TLS/bin/migration三种反例均在停止前拒绝，两服务精确ID/启动时间/重启计数不变，0stop；当前正向预检通过。取消对代理本机冻结目录的唯一硬依赖，支持显式冻结源码/新版本输出与构建摘要回执，文档给完整前置；缺/错构建输入另两反例通过。新增build入口的成功路径及新机器全量重放本轮未执行，不把它当重新构建/部署成功。短屏修改仅在 `personal-agent-workspace.tsx/css` 保留同一草稿状态；最终9个前端源与后端focus对当前源码均零漂移。

预览为本轮受控进程、仅loopback5193，非后台常驻。一次隐藏后台启动被自动审批以“blocked by policy”拒绝，未提供更细理由，没有绕过；已恢复普通受控预览，不影响保留的API/worker、原Run、截图或源码。预览进程以后退出时按上述显式环境与Vite preview命令重开，不把保留标签页当持续在线保证。

集中6登记、7操作锚点/依赖和研究静态检查通过；features生成及检查均被并行`R-1021-17 未同步到 README.md`阻断，未改他人登记或声称已刷新全局投影。`home-data check`只验当前空暂存通过，运行数据/证据不暂存。原失败与最终回执均留本机，最后截图与响应式几何在 `evidence/sandbox-python-web-20261021/`。

本轮开发/联调不会解除既存Git合并：MERGE_HEAD==HEAD3084228c，fetch成功而ff-only被拒，原负责人未结束合并前不暂存提交推送。家里数据检查与集中投影最后结果另记，不以空暂存检查当源码已交付。下一步先由原负责人处理合并，再按任务范围审阅提交并受控部署；后续W3–W6按原依赖继续，不能宣称已超过Manus或全平台完成。
