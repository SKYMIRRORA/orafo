# R-1023-07 第五批与主线harness合成验证

2026-10-26，America/Los_Angeles。沿R-1023-07同目标实施；用户跨机同步及完成缺陷要求由root集中记录。本任务从当次GitHub `origin/master=51f20b1e4f0722b7e1b07b9761504d5049ee3e21` 建立独立树 `C:/Users/qianye/.codex/worktrees/r07-main-harness-integration-20261026/orafo`，分支 `codex/r07-main-harness-integration-20261026`；复用来源 `d4a9175e5ed36f14b0c6c4beb1d52304633f8d68` 相对共同祖先 `301c08f42a7913707a6ffcf124a537bd71a16124` 的必要业务/测试差分。没有合入其旧集中账或功能投影。

整体有边界。以下为本任务独立源码/自有隔离环境的实际结果；未部署共享主台、未使用原数据库/服务、没有商业供应商调用、收费、采用或发布。root后到的G5/CLI等合成源码由root另做最终集成，不将本报告的804路由或51基线测试冒作其新同包验证。实际提交/推送SHA以本分支Git交付回读为准。

## 接入与权威边界

- 原36个精确注册专业文字岗位可按已启用固定定义，显式选择项目制作记忆和工作室知识完整预览组。默认disabled保持；无确认不选入，准备/准入/发送重核原scope、当前权限与来源。Prepared/Binding只存原固定pin/元数据，实际输入与使用沿原attempt记录。原六项剧本文字任务保持，不向媒体binding扩输入许可。
- 开发者runner增加同作者、同计划、同目标的professional.episode_writer候选→professional.script_reviewer窄交接。原offer/validate/accept_for_context与原命令查询继续；签收不表示已读、采用或关闭finding，接收者另行明确prepare/admit并真实读取professional-source和candidate-source。严格检查当前producer代次/Run成功/原final提交/完整typed报告/native来源/purge标记。
- 主线harness的有限计划、candidateReview v1、原Task下一代返工、professional_previous、JSON Pointer局部范围、完整原finding复验及服务端closure均保留。previous为原返工诊断，不是production_artifact依赖；finding/rework_plan可留其原诊断用途，其他未声明专业来源拒绝，不能静默漏掉强制读取。
- 真实知识或记忆变更/停用/撤权在Meter等待后阻新发送，双向清理保两类墓碑、原operation/Run和费用元信息。candidate失效不变成新任务或自动重派，unknown及原采用/正文仍沿原权威对象。
- 普通专业创作全流程UI与“专业方案→明确交原生episode.revise落实→script.recheck→原CAS采用”桥、其余专业/媒体观察、跨人私有候选、任意角色配对及完整团队Experiment未由本批开放。专业episode_writer的typed产物是写作方案，不是权威剧本；JSON Pointer不能作canonical块身份，也不通过放宽原采用合同接入。商业品质和用户视觉认可没有因本次测试升档。

## 冲突hunk与补修

三方应用仅3文件11个冲突hunk：admission 4、professional 6、OpenAPI描述1。先保主线侧，再合实际增量：

| 文件 | 保留/合成决定 |
| --- | --- |
| drama_agents_admission.go | 保主线planSelection校验、专业recheck/原任务返工及previous读取；专业review候选走新的strict fresh检查，原writer返工仍固定自己的上一代，不恢复来源分支“全部专业返工不支持”旧限制 |
| drama_agents_professional.go | 保主线candidateReview/locality/全finding检查。新候选fresh比较提取真正professional-source，不再要求producer.Resources只有1项，允许合法返工携previous/finding；统一真实来源完整读取和回执核对 |
| drama_production_openapi.go | 保主线计划、独审、复验、返工描述，追加固定知识/记忆pin与窄handoff语义；不取旧描述否认主线能力 |

独立复审发现新的锁序缺陷：handoff/settle/control可能先持任务行锁，再由新候选检查取memory；forget则memory→派生task清理，形成反序。先增加真实PG受控红例 `TestProfessionalContextPGPlanLocksMemoryBeforeTaskRows`，旧helper实际报“plan path bypassed the memory scope before task locks: <nil>”，4.28s/exit1。窄修原 `lockDramaKnowledgePlanTx`：读取project_id，原knowledge锁后统一取memory，再进production advisory/task/Run；非drama及非权限门语义保持，撤权后原元数据仍可结算。

绿例持原forget使用的memory scope，确认plan消费者在该锁等待，同时NOWAIT可取task行，释放后继续；不用等待PG死锁探测或降低隔离来刷绿。volume代理只读追完handoff/settle/control共用入口及previous/finding继承，最终helper与新PG测试无剩余静态阻断。

## 实际验证

Go1.26.4与本机已存FFmpeg工具；自建postgres:18.6-alpine（image sha256:77f585114c32fbca283dc835b0596f4e52b51b4c6662d7810b2f4084f60a1873），只映射127.0.0.1:55872、独立临时库及随机schema、max_locks_per_transaction=512。API8897/Web5299均本任务专用；loopback假供应商，不加载商业凭据。未借root/volume 55947、8908、5308或原shared/R12服务。

| 检查 | 实际结果与范围 |
| --- | --- |
| 三包精确44项回归 | 44顶层+359子例=403 PASS，0FAIL/0SKIP；dramacontext0.457s、harness355.240s、httpapi8.657s。覆盖专业旧36岗实际108调用、新36岗双pin、真实使用回执、来源等待撤回、恢复/清理、计划及合同；此组编译在随后锁序窄修之前，不冒称该组已验证新锁 |
| 锁序窄修后关键邻近 | 8顶层+39子例=47 PASS，0FAIL/0SKIP，125.329s。含新可控锁序、原专业finding局部返工/完整复验交接、typed handoff、Meter后变更、withdraw/forget保unknown、完成候选清理及控制，不绕开并发验证 |
| 锁序后旧记忆继承 | TestDramaMemoryPGInheritanceWaitReadsCurrentProducerInvalidation 实际1 PASS，0skip/fail，8.804s；原非专业路径等锁后读当前producer失效事实 |
| 类型化夹具专项 | 5顶层/60子例=65 PASS，0fail/skip；完整UUID/typed报告与candidateReview v1，保所有读取/伪造/重复/局部返工断言，专业recheck改为主线已支持正控 |
| 完整Web/Studio | 4406 PASS、3项原SKIP；266文件PASS/2原文件SKIP，Studio通过，10.77s。4个邻近文件先行89PASS另保，不叠加成总数 |
| 类型与生产构建 | 整仓tsc通过，Vite2759模块构建通过；原包体警告保留 |
| 真PG/HTTP+普通App | 1项Playwright14.7s、0fail/skip/retry，1440/390/320三张图均目视可读；双来源选择、四次Help往返、原ID恢复、候选签收、另一次确认、撤权保稿。fixture Go正常stop/PASS，生命周期220.79s，最终3个原Run（1协调零attempt、2文字Run各3attempt）、2准备/2产物、6次loopback wire，无商业调用 |
| Go最终全包build | go build -p1 ./... 实际exit0（锁序窄修后）；不是全后端业务测试通过 |
| 规范/TS/CLI | cmd/contracts实际生成；openapi-typescript7.10.1重新生成两份同源TS。804实际/文档操作、736路径、2139schema、0漏/多路由；最终helper变更后重生CLI并check。CLI169PASS/4原SKIP，0fail |

Go44目标及实际regex保在 `.local/r07-integration/final-test-targets.json`；其实际命令为 `go test -p1 -parallel1 ./internal/dramacontext ./internal/harness ./internal/httpapi -run <该44项精确正则> -count=1 -timeout 12m -json`。新锁及邻近8项见同目录 `lock-order-final-regression.jsonl`；旧继承并发专项为 `legacy-memory-lineage-final.jsonl`。原红组、source.patch、三方base/ours/theirs、生成/构建及UI证据都留本机，不纳Git。

首轮失败保全：合成Go首轮2个主线纯夹具仍用candidate-1/不完整typed payload，新窄handoff纯/PG夹具仍用旧无candidateReview形状；源分支还断言recheck不支持。这些与新主线合同冲突，已校准真实UUID/完整typed候选及candidateReview v1，未放松产品验证或删除安全断言。首轮整仓类型因误接原目录旧依赖而缺qrcode，确认same-lock依赖在unfinished-completion后只改本任务junction，未安装/修改共享依赖；原失败保留。

## 清理、集中账与交付

浏览器验收后写本任务stop标记，Go fixture正常PASS并停止API8897；Vite5299原session已停止。精确核原container ID、image、label和55872映射后正常stop，本任务容器71e06735f1c15c3ecdfbe38b89b9f92184c2154741a7bbee9c64acba31ce494f回读exited/exit0；三端口均无监听。未停其他进程或删除共享缓存/数据。

集中账由root统一：本批只有D-ADC-004与D-ADC-005需要按实际新证据更新，均仍有边界，无新增operation ID。应去掉“专业36岗知识直接选用本批不开放”的旧范围，改为36精确专业文字岗按启用定义和作者双确认可选；保持媒体输入/跨人/私有笔记/检索/自动质量灰度等未接。保本轮专业复验/计划已在主线事实，不降回旧分支规则。d4独有10条buglog由root按ID合，另补本轮锁序与夹具兼容/依赖环境教训，不带旧整份JSON。

仅显式提交必要业务、测试、同源生成合同/TS/CLI和本独立回执；集中台账、OpenWolf、README/AGENTS/CLAUDE及功能投影不从旧分支覆盖。实际主线合入、root新同包验证和共享部署分别记，不从本分支提交推定完成。
