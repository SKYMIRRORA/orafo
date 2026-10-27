# cd834045 后端编译与R07来源保持回执

2026-10-26。本回执固定业务源码 `cd83404525703785efbe1f3808b7d9e029405152`；R07来源提交 `8080536ffd8a5124aeefbd1d3a93442c5f3369f2`。验证在自有detached工作树 `C:/Users/qianye/.codex/worktrees/r07-final-readonly-97377523/orafo` 进行，未改root活动树、未推main、未启动模型/供应商、数据库/PG、API或worker。目录名保留首次973只读核对来源，实际HEAD已经核为cd834045，不按目录名冒认版本。该树无.codegraph，未建立索引。

## 本轮实际执行

| 检查 | 实际结果 | 范围 |
| --- | --- | --- |
| `go build -p 1 ./...` | 唯一一次，actual exit0，stdout/stderr为空 | cwd为backend，Go1.26.4；包含完整cmd/api、cmd/worker及其余backend包的编译，不启动这些程序，不等于全业务测试或部署 |
| `go test -p 1 ./internal/netpolicy -run "^(TestPublicDestinationPolicy|TestPublicDestinationIANAIPv6SpecialUse)$" -count=1 -json` | 2顶层+63子例=65 PASS，0FAIL/0SKIP | 只做地址解析/分类断言，无DNS、HTTP、provider或DB；未泛跑可能live的gateway包 |
| 来源逐blob与语义核对 | 48个R07交付路径中35逐blob未变、8份代码/测试经已审融合、5份生成物/文档已变 | 具体清单及边界见下；不能把“同目标”或“未冲突”替代实际核对 |

本轮未重新执行旧403项真实PG组、锁序后的47项、旧记忆继承并发、原14.7s页面或4406前端组；这些均保留原提交/源码时点，不能写成本次cd834045同包PG/UI重跑。最终前端、CLI及页面另由root/volume按其实际回执记录。本回执只补最终后端编译与来源保持证据。

## 未变与已融合源码

关键原件在cd834045与808逐blob相同：`production_drama_context_lock.go`、`professional_context_lock_pg_test.go`、`dramacontext/purge.go`、`drama_professional_review.go`和`drama_agents_handoffs.go`。knowledge→memory→plan→task顺序、双向撤回墓碑、professional_previous原代诊断、局部JSON Pointer范围与完整原finding复验/closure均未丢失。其余未变路径见文末35项清单。

下列8份在475三方合并中有过实际修改，不能笼统报完全无差异；本轮已核它们与8项纯harness检查通过时保存的resolved源码字节全部一致：

| 文件 | 最终保留的变化与限制 |
| --- | --- |
| harness/drama_agents_admission.go | 新增专业review/rework的PlanID及artifact ValidID早门；保原candidateResource分路、同作者当前产物strict检查、previous原返工路径与SQL/存储原err，不将所有失败包成永久候选不可用 |
| harness/drama_agents_professional.go | 保原professionalReadSources(producer)与完整native资源比较，增加显式entity-kind检查及等值读取数量早门；仅finding/rework_plan保诊断用途，未知源仍拒绝。没有退回仅kind/id/digest匹配或只许单资源 |
| harness/drama_professional_review_test.go | 完整UUID/typed夹具与/sceneBeats/0/turn断言保留；说明文字动作→转折、import格式，不移除复验断言 |
| harness/professional_handoff_runtime_pg_test.go | 两项确定性reviewer字段赋值顺序变化，candidateReview v1及实际双源读取要求保持 |
| harness/professional_handoff_test.go | 新SourceIndex原代读取正控/伪收据反例与原extra_unregistered_source反例并存，完整recheck正控仅保一份，空limitations明确化 |
| httpapi/drama_production_openapi.go | 合知识/记忆完整pin、严格原作者/代次/来源与candidateReview/rework说明，并明确professional writer输出是writing plan，不是canonical正文 |
| httpapi/drama_professional_browser_pg_test.go | candidateReview/实际evidence赋值分段，仍完整本机假供应商合同，不放松真实输入/回执要求 |
| web/lib/orafo/developer-agent-runner.ts | main的显式`z.record(z.string(), z.unknown())`兼容形式，字段/身份与scope限制不扩大；该前端行为由最终前端回归确认，后端编译不替代它 |

原8项无DB/模型纯harness融合检查为8顶层+61子例=69PASS、0fail/skip，6.615s，已由root收进合并回执；本轮仅核源码保持，没有再重复这一组来堆次数。82个Drama/Professional schema结构全部保持，只有DramaProductionPrepareRequest说明文字改变；28条drama-agents路径对象无差异。两份生成TS、backend/openapi.json、CLI目录与R07独立testing文案共5项变更应按当前整体来源理解，不能取旧804目录覆盖新组合。

## 新安全边界为何不等于R07 PG重跑

cd834045的netpolicy、Council外部地址、knowledge公共HTTP地址及gateway媒体下载校验四份文件与已读475来源逐blob一致。它们将公共抓取/媒体URL目的地址统一校验；原先这些public-only路径就拒loopback，新政策补保留地址/映射/特殊IPv6等分类，原Council/knowledge显式allowTunnel分支仍保留。它们未改R07文本Gateway.Client/AllowHTTP、pgx连接、原作者知识导入/许可与固定pin处理。

R07历史隔离回归使用httptest文本直连与自有PG，原创知识资料URL只存元数据不抓取；这些路径不进入新增public-only URL下载器。新增G5去向GET使用RepeatableRead/ReadOnly及精确原作者scope，CLI是既有HTTP的外部适配，前端fresh API identity门只在传输前增加核对，没有改专业返工或SQL权威。因此静态核查未发现推翻原PG语义结论的实际差异；这不把历史环境、测试成功或mock质量扩成当前数据库、商业供应商或最终页面已验。

professional.episode_writer的产物kind为professional_episode_writing_plan。root更正“先独审/原finding局改/完整复验，再显式交原生episode.revise落实→script.recheck→原CAS采用”的后续方向，与保留合同一致。JSON Pointer只定位方案payload字段，不能作canonical块身份，不能新增自动直接采用。此普通桥仍为未接，不从本次来源核对升档。

<details>
<summary>35个逐blob未变交付路径</summary>

```text
backend/internal/dramacontext/purge.go
backend/internal/dramacontext/purge_metadata_pg_test.go
backend/internal/harness/drama_agents_handoffs.go
backend/internal/harness/drama_agents_http.go
backend/internal/harness/drama_agents_runtime.go
backend/internal/harness/drama_knowledge_http.go
backend/internal/harness/drama_knowledge_preview.go
backend/internal/harness/drama_knowledge_task_policy_test.go
backend/internal/harness/drama_memory_http.go
backend/internal/harness/production_drama_context_lock.go
backend/internal/harness/professional_context_completed_pg_test.go
backend/internal/harness/professional_context_guards_pg_test.go
backend/internal/harness/professional_context_helpers_test.go
backend/internal/harness/professional_context_http_test.go
backend/internal/harness/professional_context_lock_pg_test.go
backend/internal/harness/professional_context_pg_test.go
backend/internal/httpapi/drama_knowledge_openapi.go
backend/internal/httpapi/drama_memory_openapi.go
backend/internal/httpapi/professional_context_openapi.go
backend/internal/httpapi/professional_context_openapi_test.go
e2e/professional-context.config.ts
e2e/professional-context.spec.ts
web/components/canvas/drama-project-knowledge.tsx
web/components/canvas/drama-project-memory.tsx
web/components/creative-team-center.tsx
web/components/developer-agent-runner.css
web/components/developer-agent-runner.tsx
web/lib/orafo/developer-agent-runner.test.ts
web/lib/orafo/drama-context-task.test.ts
web/lib/orafo/drama-context-task.ts
web/lib/orafo/drama-production.ts
web/lib/orafo/drama-project-knowledge.test.ts
web/lib/orafo/drama-project-knowledge.ts
web/lib/orafo/drama-project-memory.test.ts
web/lib/orafo/drama-project-memory.ts
```

</details>

本机原始证据位于该树被忽略的 `.local/r07-final-backend/`：go-build.log、netpolicy-tests.jsonl、source-comparison.json、final-receipt.json；不纳Git。此Markdown为可单独提交的结论回执，实际main推送、接收端回读与部署继续由集成人分别记。
