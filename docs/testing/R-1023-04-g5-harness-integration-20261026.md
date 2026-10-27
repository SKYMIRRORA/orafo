# R-1023-04：G5 与 Agent Harness 主线组合验收（2026-10-26）

本记录只证明下述冻结源码在本任务隔离环境的结果，不表示共享部署、商业模型内容质量或用户验收。需求、后续工作及跨机原话仍以 [R-1023-04 交接](../handoffs/R-1023-04-conversation-assets-integration.md)和 [R-1021-09 跨机需求汇总](../handoffs/R-1021-09-requirements-from-other-computer.md)的较晚记录为准。本文保留本轮真实失败、修复、计数和服务边界，避免跨机只剩聊天或本机 `.local`。

## 1. 源码归属与最终范围

- 独立工作树：`C:/Users/qianye/.codex/worktrees/g5-main-harness-integration-20261026/orafo`。
- 任务分支：`codex/g5-main-harness-integration-20261026`；未向主线推送，不修改原开发树或其他任务服务。
- 起点：`51f20b1e4f0722b7e1b07b9761504d5049ee3e21`，含现行 Agent Harness；G5 来源：`6bbd75e7223ad84f9bebb62e327815354c052c5e`，与起点共同基线为 `fcae9069473008cc0f7671917c5f387602e92db2`。
- 最初只提取 G5 的 31 个业务/测试路径，以 `git apply --3way --whitespace=error` 正常接入，无文本冲突；4 个合同文件从组合源码重新生成，没有拷贝旧分支生成物。
- 验证期间 GitHub 主线推进到 `fb3c3b0cf171f15ac3983226c9189eab7f52e01b`，已经正常承接 G5 和组合合同。与该主线比较，`backend/web/e2e/packages/scripts` 最终只剩下本轮音频修复的 3 个路径；随后本分支正常快进到该基线，不重复提交旧 G5 或合同。
- 独立业务提交：`6b93f1664ad22e44ecee066641363047a66a428a`，父提交即 `fb3c3b0c`，3 文件、15 行新增/3 行删除。只包含 `web/components/timeline/film-timeline.tsx`、`e2e/timeline-audio-fixture/main.tsx`、`e2e/timeline-audio.spec.ts`。可在已含 G5 的最新主线上单独承接。
- 大套验证发生在上述本树组合源码上；与新主线的代码差异核对之后没有再重跑同一大套。下述结果不冒称主代理后续 CLI 合并或合同再次生成后的复验。

31 个 G5 业务/测试路径（含 11 后端、2 E2E、18 Web）：

```text
backend/internal/data/run_trace_proof.go
backend/internal/harness/http.go
backend/internal/harness/run_trace.go
backend/internal/harness/run_trace_http.go
backend/internal/harness/run_trace_pg_test.go
backend/internal/harness/run_trace_test.go
backend/internal/harness/run_trace_types.go
backend/internal/httpapi/creation_trace_browser_pg_test.go
backend/internal/httpapi/openapi.go
backend/internal/httpapi/run_trace_openapi.go
backend/internal/httpapi/run_trace_openapi_test.go
e2e/creation-trace.integration.config.ts
e2e/creation-trace.integration.spec.ts
web/components/canvas/candidate-preview.tsx
web/components/canvas/canvas-node.tsx
web/components/canvas/generation-history.css
web/components/canvas/generation-history.tsx
web/components/canvas/workspace-activity.tsx
web/components/run-trace-dialog.css
web/components/run-trace-dialog.tsx
web/components/timeline/film-timeline.tsx
web/components/timeline/timeline-edit-tools.tsx
web/components/workbench.tsx
web/lib/orafo/run-trace-context.test.ts
web/lib/orafo/run-trace-context.ts
web/lib/orafo/run-trace-render.test.ts
web/lib/orafo/run-trace.test.ts
web/lib/orafo/run-trace.ts
web/lib/orafo/timeline-location.test.ts
web/lib/orafo/timeline-location.ts
web/lib/orafo/timeline-tools-binding.test.ts
```

4 个组合合同路径：`backend/openapi.json`、`backend/generated/api.d.ts`、`web/lib/orafo/generated/api.d.ts`、`packages/cli/src/catalog.mjs`。初始 35 个路径与本轮音频新增的 2 个 E2E 路径合计为 37 个不同受检路径；`film-timeline.tsx` 重叠，不重复计数。此清单描述本轮整合范围，不表示主线缺少这些文件。

## 2. 新发现的音频定位缺陷

真实 `FilmTimeline` 正在播放时，从原任务追溯定位一个有效 usage，原实现仅 `setPlaying(false)`。界面已经显示“播放”，实际 AudioContext 仍为 running，播放意图也未撤销；下一次点播放会先执行暂停，需多点一次才能恢复。新增真实组件用例在修复前红 1 例，证据留在 `audio-red/`，不是仅凭静态推断。

修复仅在定位通过 scope、片段身份、当前基线与草稿 checkpoint 后撤销播放 intent、递增请求代次、暂停 mixer 并清理 starting，再沿原路径选中/聚焦片段。无效定位或保存失败仍沿原拒绝路径，不提前打断播放。回归断言同一音频上下文暂停、媒体 paused，且一次点击即可恢复有声播放，不新增存活 source。

## 3. 环境与运行边界

- Node `22.22.2`，React `19.2.6`，Vite `8.0.13`，Go `1.26.4`。Go 实际位置为 `C:/Users/qianye/.workbuddy/binaries/go/go/bin/go.exe`。
- 根、Web 与 CLI 的 `node_modules` 仅在本树创建 junction，复用 `C:/Users/qianye/.codex/worktrees/unfinished-completion/orafo` 对应依赖目录；未安装或改动其他树依赖。锁文件 SHA256：`aff135a062995a238750e8768f0a838738cd21043156abc29e7c9491afa232b1`。
- 测试页面明确 `ORAFO_DEV_AUTO_LOGIN=false`。真实 App 使用本任务 API、原 HTTPAPI/Runtime/Activities/Meter/Sink 和真实 PostgreSQL；仅图片供应商为本地确定性实现，不将业务持久化改成 mock。
- 自有 PostgreSQL：`orafo-g5-harness-integration-20261026`，镜像 `postgres:18.6-alpine`，仅回环端口 `55947`，容器 ID `ae073ae37afba3386fbd479b729759a4d00f1b2705e555098924f09c5a815417`，自有数据卷同名。真实 App 测试 API `8908`、preview `5308`；音频组件测试使用专属 `5324`。
- 本轮没有 SSH、共享 API/worker 更新、迁移共享库或商业模型调用。合成 PNG/音频/视频只用于功能验收，不代表生成质量或视觉认可。

## 4. 最终结果与计数口径

| 范围 | 本轮最终结果 | 本地证据（均在 `.local/g5-main-integration/`） |
| --- | --- | --- |
| G5/时间线/创作团队邻近 10 个 Web 专项文件 | 129 PASS，0 FAIL，0 SKIP | `frontend-targeted.json` |
| 整仓 Web Vitest | 4441 总例，4438 PASS，0 FAIL，3 原有 SKIP | `frontend-full.json` |
| Studio 脚本 | PASS | `studio.log` |
| 整仓 Web TypeScript | PASS | `typecheck-final.log`（成功时为空） |
| 标准生产 Vite 构建 | PASS，2763 模块 | `build-final.log`、`dist/` |
| 真浏览器音频组件全组 | 17 PASS，0 FAIL/SKIP/flaky，19.000 秒 | `audio-final/results.json`、`audio-final.log`、`audio-final-dist/` |
| Go RunTrace + 实际 HTTP/PG 专项 | 7 顶层 + 16 子例 = 23 PASS，0 FAIL/SKIP | `backend-targeted.decoded.jsonl` |
| 普通 App 真实 HTTP/PG 两链 | 2 PASS，0 FAIL/SKIP/flaky，21.481 秒，retries=0 | `browser-e2e-r2/report.json`、页面证据/trace |
| 长驻 App fixture 测试本身 | 1 PASS；含等待浏览器的 292.07 秒 | `browser-fixture-r1.log`、`browser-fixture-r1/summary.json` |
| CLI 回归 | 173 总例，169 PASS，0 FAIL，4 原有 opt-in SKIP | `cli-tests-final.log` |
| 合同检查 | 805 operations / 737 paths / 2150 schemas，805 已注册、0 未注册 | `cli-check.log` |
| 按路径暂存、差异和 home-data 检查 | PASS，证据/运行数据未入暂存 | 业务提交 `6b93f166` 的提交回执 |

计数修正：Go 的 23 已经包含 OpenAPI 用例，其中 RunTrace 22（含 OpenAPI）加实际 HTTP 1；不能再额外加一次 OpenAPI。前端 129 专项属于整仓 4438 的覆盖子集，不能相加成独立通过总数。长驻 fixture 1 与页面 2 分开报告，也不冒充新增产品用例。

Go 七个顶层实际通过用例：

```text
TestRunTracePGProofPrivateScopeAndCurrentReplyFence
TestRunTracePGOriginalNodeAndProductionPointers
TestRunTraceStrictScopeAndBodyFreeMetadata
TestRunTraceOutputIdentityDoesNotTrustProvenance
TestRunTraceTotalRowBudgetNeverTruncates
TestCreationTraceHTTPActualCandidateAdoptionAndUsagePG
TestRunTraceOpenAPIReadOnlyMetadata
```

前端 10 个专项文件为 `run-trace.test.ts`、`run-trace-context.test.ts`、`run-trace-render.test.ts`、`timeline-location.test.ts`、`timeline-tools-binding.test.ts`、`timeline-editor-draft.test.ts`、`timeline-recovery-render.test.ts`、`timeline-edit-plan.test.ts`、`timeline-audio-preview.test.ts`、`project-team-creative.test.ts`。

普通 App 第一链从真实候选显式采用，向同一 Take 建两处 usage，追溯并精确定位第二处及 2 秒 seek；第二链主动丢失两次原 GET 响应，显示真实读取错误，人工回读后刷新从历史恢复同一个 Run ID。**导航/追溯阶段**断言不新增执行、费用或采用；不把整条含显式建候选/采用的验收流程称为“零写入”。fixture 最后汇总为 assets=2、attempts=2、billingUsageRows=2、commands=13、imagePosts=2、runs=2、takes=2、commercialProviderCalls=0。只有本地确定性供应商，无真实商业费用；第二个结果不被自动采用。

## 5. 可复验命令与合同

以下路径均相对本任务根；Go 命令从 `backend` 执行，已配置仅本任务回环 PG 的 `ORAFO_TEST_DATABASE_URL`，不在文档复制数据库凭据。

```text
# Go 实际专项：GOMAXPROCS=4，ORAFO_TRACE_HTTP_REAL=1
go test -buildvcs=false -p 1 -parallel 1 ./internal/harness ./internal/httpapi -run '^(TestRunTrace|TestCreationTraceHTTPActualCandidateAdoptionAndUsagePG)' -count=1 -json

# 浏览器专用原链 fixture：启动后等 ready，再跑普通 App 测试；完成后写本任务 stop 标记
go test -buildvcs=false -p 1 -parallel 1 ./internal/httpapi -run '^TestCreationTraceBrowserFixturePG$' -count=1 -timeout=30m -json

# Web 单独类型检查、整仓 Vitest 和 Studio 检查均完成；标准产物从 web 目录构建
# ORAFO_DEV_AUTO_LOGIN=false
node ../node_modules/vite/bin/vite.js build --outDir C:/Users/qianye/.codex/worktrees/g5-main-harness-integration-20261026/orafo/.local/g5-main-integration/dist

# 从 web 启动同一生产包：ORAFO_API_TARGET=http://127.0.0.1:8908，ORAFO_DEV_AUTO_LOGIN=false
node ../node_modules/vite/bin/vite.js preview --host 127.0.0.1 --port 5308 --strictPort --outDir C:/Users/qianye/.codex/worktrees/g5-main-harness-integration-20261026/orafo/.local/g5-main-integration/dist

# ORAFO_TRACE_E2E_OUTPUT=<本树>/.local/g5-main-integration/browser-e2e-r2
# ORAFO_TRACE_E2E_ACCOUNT=G5-main-harness
node node_modules/@playwright/test/cli.js test -c e2e/creation-trace.integration.config.ts

# 已构建专属音频组件包；ORAFO_TIMELINE_AUDIO_DIST 指该包，EVIDENCE 指 audio-final
node node_modules/@playwright/test/cli.js test -c e2e/timeline-audio.config.ts
node --test packages/cli/test/*.test.mjs
node scripts/update-cli-catalog.mjs --check
```

合同从组合源码执行 `go run -buildvcs=false -p=2 ./cmd/contracts`，再用已缓存 `openapi-typescript 7.10.1` 生成后端声明、复制同一声明到 Web，最后执行 `node scripts/update-cli-catalog.mjs`。当轮合同摘要：

```text
registeredRoutesSha256=9e6c6632d6f64b7089720ab19cf6a7ada51b408c2a5e0003e83df81176f743e1
sourceSha256=a7f1ae99e86d947fadd0d2c515a1a8288027fdf82a97d51c7face11c09b83bb4
runtimeSourcesSha256=b4ce6da1644f85c9828d12481dc00c97294bce42bbf2ed2e0781731d26fed963
```

这些是本轮 fb3 组合合同，不覆盖之后 CLI 新提交的最终重生结果。未单独构建/启动共享 API 或 worker 二进制，不挪用旧分支二进制通过记录。

## 6. 失败留存与修复归属

1. **实际产品缺陷**：原任务定位时音频未暂停，新增组件用例红 1；只做第 2 节窄修复，最终音频全 17 通过。`audio-red/`、`audio-red.log`、`audio-red-dist/` 原样留存。
2. **真实 App 首轮启动方式错误**：误用面向离线组件的 `e2e/help-center.server.mjs`，其代理明确固定到 `127.0.0.1:1`，两例在认证状态读取处 502，未到本任务 API，未新增 Run。改用指向自有 API 的 Vite preview，产品认证/测试断言未放宽；最终 2 通过。首轮 `browser-e2e-r1/` 和启动日志保留。
3. **CLI 首轮依赖缺口**：本树缺少 CLI workspace 的 `node_modules`，8 个测试文件因 `ERR_MODULE_NOT_FOUND: ajv-formats` 未能加载。补本树只读依赖 junction 后最终 169 PASS/4 SKIP，无源码或锁文件修改；`cli-tests.log` 与最终日志并存。
4. **日志解析口径**：PowerShell 将 Go 重定向原日志写为 UTF-16LE，初次按 UTF-8 统计误得 0；保留原 `backend-targeted.jsonl`，按 BOM 解码写 `backend-targeted.decoded.jsonl` 后核得 23 PASS。不是业务失败，也不删改原日志。
5. 构建仍有原有大 chunk/动态导入提示；没有把 warning 写成构建失败。一次因旧版巨长测试行不匹配而失败的 apply_patch 未改动文件，随后在唯一用例标题处插入新例，没有覆盖主线更完整的音频图/seek 断言。

## 7. 清理与仍停着的关口

浏览器结束后仅向本任务 fixture 写 `stop` 标记，它自然退出 PASS；再核自有 PG 内 fixture schema 数为 0。API `8908` 随 fixture 结束，preview `5308` 停止；按完整容器 ID 核身份后停止本任务 PG，保留自有卷和证据。最终只读回执为该容器 `exited`，`5308/8908/55947` 无监听。未停止其他任务/共享容器，未删除原开发树、媒体或运行库。

G5 此切片仍是私有原 Run/已证候选、采用及当前剪辑使用位置的只读关联，不等于会话全文/所有 Production 导航、公开 sourceEpoch/outbox 撤回协议或全部 G5 后续范围已开放。实际来源/权限变化、当前作者/工程/分支、输出登记与采用证明、总行数预算、原 ID 和新鲜回读围栏保持；不靠来源 JSON 自报证明已采用。

本轮没有访问另一台电脑数据库或对其 unknown Run 重新派发、取消、重试、释费或改采用；“原 unknown 保持”指本轮未干预，不能写成已在远端现场复验。原商业费用、unknown 原 Run/attempt、显式采用和共享部署闸门不变。共享部署、商业真实质量及用户评阅仍须另有授权和各自证据。

## 8. 本地证据摘要校验

原始运行数据、PNG/媒体、浏览器 trace 和依赖 junction 均留在本机 ignored `.local`，没有入 Git。下列 SHA256 只方便原机复核，不声称跨机已有原始产物；Git 可同步的是本文与源/测试提交。

| 相对 `.local/g5-main-integration/` 路径 | SHA256 |
| --- | --- |
| `frontend-full.json` | `76604d7051fa8d2fd5b1823fb6bb9ea9effa71b2a58d285205d4c7e991de53da` |
| `frontend-targeted.json` | `05c1854e0e653cf2745b33f7a7eed3549d8dc38914e0571456110e0f21719d8b` |
| `audio-final/results.json` | `0031d80c3642dbd90868f2873886c6234b41ea63f44e3a21fd0c7c8168dad932` |
| `browser-e2e-r2/report.json` | `8cc31964eb669d41b980463ee787cc19bd7cb2b929e2e94ffad47b6f95978859` |
| `backend-targeted.decoded.jsonl` | `9f64863bae1ecf237dd0b4cf8bd357134560e32bec34503500eed11930ff6abf` |
