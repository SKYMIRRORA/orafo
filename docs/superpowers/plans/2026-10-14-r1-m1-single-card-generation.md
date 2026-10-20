# R1 · M1 单卡生成闭环 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 画布上任意一张图像卡（分镜、人物、场景）都能用 Go 后端生成 1–4 张候选，可以挑选采用、撤销采用、失败重试、取消；刷新页面或重启后端后状态正确。图片可以上传成候选，项目参考图会带进生成请求，制作进度和模型能力在界面上看得到，开发期出图有上限。

**Architecture:** 后端补四处缺口：
- 出图尺寸覆盖全部画幅，并在候选上记下生成描述。
- 新命令 `take.clear` 让卡片回到“未采用”。
- 用量账本加开发期出图上限。
- 通用生成接口接受 `referenceAssetIds`，复用现有 Seedream 多参考适配器。

测试档用本机模拟供应商冒充 MiniMax 和 Seedream，端到端测试不花钱。前端分三层：
- **适配层：** 映射快照里的候选，把“采用/撤销采用”翻译成 `take.select`/`take.clear`；同步队列遇到版本冲突时，按最新版本重放未保存的编辑。
- **制作状态控制器（每个项目一个）：** 轮询任务列表，负责提交、重试、取消和“已看”标记。
- **界面：** 卡片加候选栏和状态角标，画布顶栏加制作进度，设置里显示模型能力与用量。

**Tech Stack:** Go 1.26.4、PostgreSQL 18.6、Temporal、React 19、Vite 8、Vitest、Playwright（本机 Edge）、Node 内置模块（模拟供应商与 PNG 编码）。

**Spec:** `docs/superpowers/specs/2026-10-13-orafo-v1-design.md`（第 3.1 节 A3–A4、3.3 节 C3/C4/C6/C7、第 4 节、5.2–5.3 节、第 6 节、8.1 节 A-02–A-05、8.3 节 C-05–C-07/C-10/C-11、第 9 节 M1、第 10 节 Q7/Q8、第 11 节第 4/7/14 条）

## Global Constraints

- 沿用 M0：
  - Go 是唯一后端。
  - 现有容器（`orafo-studio-*`、`orafo-private-*`、`orafo-rebuild-*`、`orafo-method-validation-*`）不启动、不停止、不写入。
  - 开发栈 `orafo-v1`，端口 PostgreSQL 55432、Temporal 7240、API 8790（测试档 8791）、Vite 5173（测试档 5174）。
  - 密钥只在 `backend/.env.local`，不得出现在日志、报告和前端包里。
  - 所有写入经 `POST /api/v1/projects/{id}/commands`，改已有对象带 `expectedRevisions`；`take.select` 要带候选和所属实体的版本。
- R2：每次生成都产生候选，不自动替换当前采用版本。采用是用户的显式动作，可以撤销。生成结果绝不自动 `take.select`。
- R3：提交时冻结目标卡片 id、发给模型的完整描述（`goal`）、尺寸和参考图 asset id。之后换选卡片或改描述，不影响已提交的任务。
- R4：生成期间改了同一张卡，编辑照常保存。新候选照样进候选栏；它的生成描述和卡片当前描述不一致时，标“基于旧版本”。
- R6：任务状态以后端为准，刷新后重新读取。取消后不再发起新的付费调用。网络重试只重发同一个任务 id；失败或“结果未知”的任务，前端从不自动重新提交。
- R7：只有真实解码通过的文件才算成功。模拟供应商只在测试档运行（`127.0.0.1:8799`），它生成的图上印有醒目的 “MOCK” 字样。
- R8：能力未配置时按钮置灰并写明原因。项目有参考图但参考图出图未配置时，不静默丢掉参考图，而是置灰说明。
- Q7：单张卡一次 1–4 张直接生成；一次操作合计超过 4 张图，先弹确认，写明卡片数、每张张数和总张数。
- Q8：开发档出图上限 80 张，变量 `ORAFO_DEV_CAP_IMAGES`，后端在每次付费调用前检查；测试档不设上限。视频和配音上限在 M3 接入对应链路时加。
- 默认每次生成 2 张，可选 1–4（第 11 节第 4 条）。
- 画幅到出图尺寸固定为：16:9→`1536x864`、9:16→`864x1536`、1:1→`1024x1024`、4:3→`1152x864`、3:4→`864x1152`、4:5→`1024x1280`、2.35:1→`1536x656`。人物卡一律用 3:4（`864x1152`），场景卡和分镜卡跟项目画幅。
- 用户可见文案：
  - 用词限于“生成、候选、采用、制作进度、参考图、画面”，不出现 Run、Take、Admission。
  - 错误提示用中文并给出下一步，不显示后端原始错误消息（可能含地址）。设置页可以显示模型名。
- 视觉沿用现有暗色设计和 `components/ui` 组件；新样式追加到 `web/app/globals.css`，复用现有 CSS 变量。
- 不自动 `git commit`；各任务的检查点步骤只列出改动文件。
- 需要真实数据库的 Go 测试一律用 `npm run test:backend:db -- <go test 参数>`（Task 1 建）。它用数据库 `orafo_gotest`，绝不打印连接串。

## Review Focus

- **生成中改描述或改项目名：** 卡片正在生成时改它的描述，或改项目名，编辑必须保存成功，不能被“内容已在别处更新”丢掉（每个生成结果都会让项目版本加 1）。→ Task 7 sync 测试 (b)。
- **撤销首次采用：** 卡片原来没有画面，采用一张候选后点撤销。重新载入后卡片仍是空的（`take.clear` 已落库），候选都还在。→ Task 2 的 Go 测试、Task 6 的 diff 测试、Task 13 场景 1。
- **生成中刷新：** 两张候选生成中刷新页面，角标恢复为“生成中”；完成后出现两张候选，模拟供应商只收到两次请求。→ Task 8 production 测试 (c)、Task 13 场景 3。
- **提交时网络抖动：** 同一任务 id 重发，后端返回原任务，不多扣一次费。→ Task 8 runtime 测试 (b)。
- **两张里失败一张：** 卡片同时显示一张候选和一条失败原因，“重试”只补发一个任务。→ Task 8 production 测试 (d)、Task 13 场景 2。

---

### Task 1: 出图尺寸覆盖全部画幅，候选记下生成描述

**Files:**
- Create: `scripts/go-test.mjs`；根 `package.json` 加脚本 `"test:backend:db": "node scripts/go-test.mjs"`
- Modify: `backend/internal/gateway/gateway.go`（第 211 行附近的尺寸白名单；第 356 行附近图片结果的 provenance）
- Modify: `backend/internal/harness/http.go`（CreateRun 图片校验，第 502–527 行附近）
- Test: `backend/internal/gateway/image_sizes_test.go`、`backend/internal/harness/create_run_size_test.go`

**Interfaces:**
- Produces：`node scripts/go-test.mjs [go test 参数…]`。
  - 从 `backend/.env.local` 读 `POSTGRES_PASSWORD`；数据库 `orafo_gotest` 不存在时，用 `docker compose -p orafo-v1 … exec -T postgres psql` 创建。
  - 以 `ORAFO_TEST_DATABASE_URL=postgres://orafo:<pw>@127.0.0.1:55432/orafo_gotest?sslmode=disable` 在 `backend/` 下运行 `go test <参数>`，退出码透传。
  - 只打印 go test 的输出。
- Produces：`gateway.ImageSizeAllowed(protocol, size string) bool`。
  - `minimax` 协议接受 Global Constraints 尺寸表的 7 个尺寸，以及现有的 `1536x1024`、`1024x1536`。
  - 其他协议保持 `1024x1024|1536x1024|1024x1536`。
  - 空字符串返回 true。
  - 网关现有校验改为调用它。
- Produces：图片任务产出的候选 provenance 新增 `prompt`（实际发给模型的完整文本，即 `imagePrompt(request)`，超过 4000 字符截断）与 `size`（请求的尺寸）。`runId` 已有。
- Produces：`POST /runtime/runs` 遇到 `modality=image` 且 `size` 不被当前出图通道接受时，返回 400 `{"code":"CONTROL_UNSUPPORTED","message":"这个画幅暂不支持出图"}`，不建任务。

- [ ] **Step 1: 写失败测试**
  - `TestMiniMaxAcceptsEveryProjectRatio`：7 个尺寸对 `minimax` 均为 true；`864x1536` 对其他协议为 false。
  - `TestImageProvenanceRecordsPromptAndSize`：按 gateway 现有测试的 loopback MiniMax 写法，以 size `864x1536`、goal `雨夜街角` 调用。断言请求体 `width=864`、`height=1536`；结果 provenance 的 `prompt` 含 `雨夜街角`，`size` 为 `864x1536`。
  - `TestCreateRunRejectsUnsupportedImageSize`：size `999x999` 返回 400 `CONTROL_UNSUPPORTED`，且库里没有新任务。需要数据库时用下一步的脚本。
- [ ] **Step 2: 写 `scripts/go-test.mjs` 并运行** `npm run test:backend:db -- ./internal/gateway/ ./internal/harness/ -run "ProjectRatio|PromptAndSize|UnsupportedImageSize" -count=1`，预期 FAIL。
- [ ] **Step 3: 实现** `ImageSizeAllowed`、provenance 字段和 CreateRun 预检。
- [ ] **Step 4: 运行** 同上，预期 PASS；再跑 `go test ./internal/gateway/ -count=1` 与 `go build ./...`（cwd `backend`）。
- [ ] **Step 5: 检查点** 列出改动文件。

### Task 2: 撤销采用：`take.clear` 命令

**Files:**
- Modify: `backend/internal/data/commands.go`（`take.select` 分支附近新增 `take.clear`，payload 校验、scope 与 expected 检查放在同一处）
- Modify: `backend/internal/data/command_receipt.go:265-285`（`guardAdoptionUndo`）
- Modify: `backend/internal/httpapi/openapi.go`（命令 payload 表加 `take.clear`）；运行 `go run ./cmd/contracts` 重新生成 `backend/openapi.json` 与 `backend/generated/api.d.ts`
- Create: `backend/migrations/078_take_clear.sql`
- Test: `backend/internal/data/take_clear_test.go`

**Interfaces:**
- Produces：命令 `take.clear`。
  - payload：`{"entityId":"<uuid>"}`。
  - `scope.entityIds` 必须含该实体；`expectedRevisions` 必须含该实体，以及它在当前分支上每个已采用候选（`selected=true`）的版本。
  - 效果：这些候选变为 `selected=false`、`status="candidate"`，版本加 1；实体版本加 1。
  - 实体没有已采用候选时返回 `invalid_argument`，message 为“这张卡片当前没有采用的画面”。
- Produces：`command.undo` 撤销 `take.clear` 后恢复原采用。`take.clear` 之后再撤销更早的 `take.select`，返回 `undo_conflict`。
- 允许列表要改全（cerebrum Do-Not-Repeat）：
  - 先在 `backend/` 全仓搜索 `"take.select"` 和 `'take.select'`，逐一查看每个列举命令类型的地方：Go 列表、迁移里的 CHECK 约束、OpenAPI、MCP 工具表、各类 receipt/admission 检查。
  - 凡是普通 HTTP 命令要经过的，都加上 `take.clear`。
  - 迁移只重建“列举了 `take.select` 的现行约束”，列表以最新定义（多为 `077_graphic_clips.sql`）为准再加 `take.clear`。
  - 报告里逐条列出每一处及处理方式。

- [ ] **Step 1: 写失败测试**（用 `data` 包现有的 `fixture`/`envelope` 写法，经过和 HTTP 命令相同的写入路径，包括 receipt）。
  - `TestTakeClearLeavesEntityWithoutAdoption`：实体挂两张候选，采用第一张，再清除。快照里没有已采用候选，第一张 `status` 为 `candidate`，候选与实体版本都加了 1。
  - `TestTakeClearRequiresRevisions`：缺候选版本返回 `revision_required`；版本过期返回 `revision_conflict`。
  - `TestTakeClearWithoutAdoptionIsRejected`：返回 `invalid_argument`。
  - `TestUndoTakeClearRestoresAdoption`：撤销清除后第一张重新被采用。
  - `TestUndoOlderSelectAfterClearConflicts`：返回 `undo_conflict`。
- [ ] **Step 2: 运行** `npm run test:backend:db -- ./internal/data/ -run "TakeClear" -count=1`，预期 FAIL。
- [ ] **Step 3: 实现**命令、守卫、迁移和 OpenAPI，并重新生成契约文件。
- [ ] **Step 4: 运行**同上，预期 PASS；再跑 `npm run test:backend:db -- ./internal/data/ ./internal/httpapi/ -count=1`（含 `TestOpenAPIGenerationDeterministicAndCurrent`）与 `go build ./...`。
- [ ] **Step 5: 检查点** 列出改动文件。

### Task 3: 用量账本与开发期出图上限

**Files:**
- Create: `backend/migrations/079_provider_usage.sql`
- Create: `backend/internal/harness/usage.go`
- Modify: `backend/internal/harness/activities.go:614-638`（`PrepareAttempt` 之后、`Gateway.Generate` 之前）
- Modify: `backend/internal/harness/http.go`（新路由）；读取环境变量的配置处（worker 与 API 启动代码）
- Test: `backend/internal/harness/usage_test.go`

**Interfaces:**
- Produces：表 `provider_usage`。
  - 列：`id uuid primary key`、`workspace_id uuid not null`、`project_id uuid not null`、`run_id uuid`、`modality text not null check (modality in ('image','video','speech','text'))`、`units numeric not null check (units >= 0)`、`created_at timestamptz not null default now()`。
  - 索引：`(workspace_id, modality)`、`(project_id)`。
- Produces：`ORAFO_DEV_CAP_IMAGES` 取非负整数，空或 0 表示不限，worker 启动时读取。
- Produces：图片的每次付费调用前：
  - 在一个事务里取 `pg_advisory_xact_lock`，然后统计该工作区 `modality='image'` 的 units 之和。
  - 已达上限：不调用模型，本次尝试以 `code: "DEV_CAP_REACHED"`、`message: "已达到开发期出图上限（{cap} 张）"`、certainty `not_dispatched` 失败，任务最终 `failed`。
  - 未达上限：先写一行 `units=1`，再调用模型。调用失败也计数。
- Produces：文本调用成功且有 token 用量时，写一行 `units=输入+输出 token`，不设上限。
- Produces：`GET /api/v1/runtime/usage[?projectId=<uuid>]`，需要登录。
  - 返回 200：`{"caps":{"images":80},"used":{"images":0,"videoSeconds":0,"speechSeconds":0,"textTokens":0},"project":{"images":0,"videoSeconds":0,"speechSeconds":0,"textTokens":0}}`。
  - 不限时 `caps.images` 为 `null`；不带 `projectId` 时 `project` 为 `null`；`projectId` 不属于当前工作区返回 404。
  - `videoSeconds`、`speechSeconds` 在 M1 恒为现有记录之和（目前为 0）。

- [ ] **Step 1: 写失败测试**（参照 `production_integration_test.go` 的假网关写法）。
  - `TestDevCapStopsImageCallsBeforeProvider`：上限 2，假网关计数，连续 3 个图片任务。前两个调用了模型；第三个任务 `failed`，`reason` 以 `DEV_CAP_REACHED` 开头；网关调用次数为 2。
  - `TestFailedImageCallStillCounts`：网关返回错误，账本仍记 1。
  - `TestUsageEndpointSumsByProject`：两个项目各有记录。接口分别返回本项目与工作区合计；上限为 0 时 `caps.images` 为 `null`；别的工作区的项目返回 404。
- [ ] **Step 2: 运行** `npm run test:backend:db -- ./internal/harness/ -run "DevCap|FailedImageCallStillCounts|UsageEndpoint" -count=1`，预期 FAIL。
- [ ] **Step 3: 实现** 迁移、`usage.go`、调用点与路由。
- [ ] **Step 4: 运行** 同上，预期 PASS；再跑 `go build ./...`。
- [ ] **Step 5: 检查点** 列出改动文件。

### Task 4: 参考图出图走 Seedream，并补齐运行接口文档

**Files:**
- Modify: `backend/internal/harness/http.go`（`CreateRunRequest` 新字段，校验，写进任务数据）
- Modify: `backend/internal/harness/activities.go`（执行时载入参考图字节，设置 `ImageReferencePlan`、`ImageReferences`）
- Modify: `backend/internal/gateway/seedream_reference.go`（尺寸与 provenance，按需）
- Modify: 运行路由的 OpenAPI 注册处（`registerRunDisplayOpenAPI` 一带）；运行 `go run ./cmd/contracts`
- Test: `backend/internal/harness/reference_assets_test.go`、`backend/internal/gateway/seedream_sizes_test.go`

**Interfaces:**
- Consumes：`ImageReferenceConfiguration`、`ValidateImageReferenceBytes`、`Gateway.Generate` 的 `ImageReferencePlan`/`ImageReferences` 路径（现由 story method 使用），以及 Task 1 的 provenance 字段。
- Produces：`POST /runtime/runs` 接受 `referenceAssetIds: string[]`。
  - 仅限 `modality=image`；1–3 个，不重复。
  - 每个必须是同一项目的图片素材（PNG 或 JPEG），并满足 `ValidateImageReferenceBytes` 的限制。
  - 不能和 `referenceInputs`、`imageEdit` 同时出现。
  - 不满足时返回 400，码 `IMAGE_REFERENCE_INPUT_INVALID`，消息“参考图不可用：<中文原因>”，原因不含路径和地址。
  - `image.multireference` 不可用时返回 409，码 `CAPABILITY_UNAVAILABLE`，消息“参考图出图还没有配置”。
  - 这两处都走现有 runtime `writeError`，响应体是 `{"error":{"code","message"}}`，不要新做顶层 `{code,message}`。`writeError` 目前不会把 `CAPABILITY_UNAVAILABLE` 映射成 409，需要补上。`RuntimeError.Error()` 会给消息加上 `CODE: ` 前缀，前端会去掉，测试断言码和中文即可。
- Produces：带参考图的任务走 `generateSeedreamReference`。
  - 请求的 `image` 数组按 `referenceAssetIds` 的顺序放入参考图，`size` 用请求的尺寸。
  - 参考图角色选 `ValidateImageReferenceBytes` 接受的通用角色，在报告里写明选了哪个、为什么。
  - Global Constraints 尺寸表的 7 个尺寸都能用于参考图出图。若适配器有尺寸表，就补齐；若 Seedream 不接受某个尺寸，报告里写明原因和替代尺寸。
- Produces：任务 JSON（`GET /runtime/runs/{id}` 和列表）带回 `referenceAssetIds`；候选 provenance 含 `prompt`、`size`、`referenceAssetIds`、`runId`。
  - 合并，不要替换。`seedream_reference.go` 现在整份换掉 provenance，会丢掉 Task 1 的 `prompt` 和 `size`。`activities.go` 在 `ReferenceInputs` 非空时用 `referenceProvenance` 整份换掉，那是旧的身份参考路径。新的 `referenceAssetIds` 不得走那次替换；在适配器已有的字段上补上 `prompt`、`size`、`referenceAssetIds`、`runId`。
  - 带 `referenceAssetIds` 的 CreateRun 按 Seedream 尺寸表预检。尺寸表补齐到 Global Constraints 的 7 个尺寸；若某个尺寸适配器确实不能发，在报告里写明原因和替代尺寸，并让预检拒绝它（沿用 Task 1 的“这个画幅暂不支持出图”）。
- Produces：`backend/openapi.json` 包含 `/runtime/runs/{runID}/events`、`/runtime/runs/{runID}/inputs`、`/runtime/capabilities`、`/runtime/usage`，`CreateRunRequest` 里有 `referenceAssetIds`。

- [ ] **Step 1: 写失败测试**
  - `TestReferenceAssetsReachSeedream`：项目里上传两张 PNG，接 loopback Seedream 服务，用 `referenceAssetIds:[a,b]`、size `1536x656` 建任务并执行。服务收到的 `image` 长度为 2，依次是这两张图的 data URI，`size` 为 `1536x656`；产出候选的 provenance 里 `referenceAssetIds` 为 `[a,b]`。
  - `TestReferenceAssetsMustBelongToProject`：返回 400 `IMAGE_REFERENCE_INPUT_INVALID`。
  - `TestReferenceAssetsNeedMultireference`：参考图通道未配置时返回 409 `CAPABILITY_UNAVAILABLE`。
  - `TestSeedreamAcceptsEveryProjectRatio`：适配器有尺寸校验时，覆盖尺寸表的 7 个尺寸。
- [ ] **Step 2: 运行** `npm run test:backend:db -- ./internal/harness/ ./internal/gateway/ -run "ReferenceAssets|SeedreamAcceptsEveryProjectRatio" -count=1`，预期 FAIL。
- [ ] **Step 3: 实现**，并重新生成契约文件。
- [ ] **Step 4: 运行**同上，预期 PASS；再跑 `npm run test:backend:db -- ./internal/httpapi/ -run OpenAPI -count=1` 与 `go build ./...`。
- [ ] **Step 5: 检查点** 列出改动文件。

### Task 5: 测试档模拟供应商

**Files:**
- Create: `scripts/lib/png.mjs`、`scripts/lib/png.test.mjs`
- Create: `scripts/mock-providers.mjs`、`scripts/mock-providers.test.mjs`
- Modify: `scripts/dev.mjs`（`profileEnv` 与 `main`）
- Modify: 根 `package.json`（`test` 脚本加入两个新测试文件）

**Interfaces:**
- Produces：`encodePng(width: number, height: number, pixel: (x: number, y: number) => [number, number, number]): Buffer`。格式为 8 位 RGB，用 `zlib.deflateSync` 压缩，标准 CRC32。
- Produces：`mockImage(width: number, height: number, seed: string): Buffer`。画面是深色底，加按 `seed` 着色的斜条纹，正中是白色 “MOCK” 字样：用内置 5×7 点阵字，字高约为画面高度的 1/5。
- Produces：`startMockProviders(options?: { port?: number; slowMs?: number }): Promise<{ url: string; requests(): MockLog; reset(): void; close(): Promise<void> }>`。
  - 默认 `port` 为 8799，`slowMs` 为 6000。
  - `MockLog = { minimax: { prompt: string; width: number; height: number; at: number }[]; seedream: { prompt: string; size: string; images: number; at: number }[] }`。
- 路由：
  - `POST /v1/image_generation`（MiniMax）：要求带 `Authorization: Bearer`，读 `prompt`、`width`、`height`，回 `{"id":"mock-<n>","data":{"image_base64":["<base64 PNG>"]},"base_resp":{"status_code":0,"status_msg":"success"}}`。
  - `POST /api/v3/images/generations`（Seedream）：按 `backend/internal/gateway/seedream_reference.go` 实际解析的格式，回一张恰为请求 `size` 的 PNG。
  - `GET /__mock/requests` 返回 `MockLog`；`POST /__mock/reset` 清空。
- 描述里的标记：
  - `[[slow]]`：等 `slowMs` 再回。
  - `[[fail-once]]`：同一描述第一次返回供应商明确拒绝，之后正常。选用的拒绝响应必须让 Go 适配器把任务判为 `failed`，而不是“结果未知”；用 Go 适配器实际验证，并在报告写明。
  - `[[fail]]`：每次都明确拒绝。
- Produces（`dev.mjs`）：
  - 测试档在启动 API 前调用 `startMockProviders({ port: 8799 })`，并设置以下变量；文本、视频、配音、识别相关变量保持清空：
    - `ORAFO_IMAGE_ENDPOINT=http://127.0.0.1:8799/v1/image_generation`
    - `ORAFO_IMAGE_MODEL=image-01`
    - `ORAFO_IMAGE_API_KEY=mock-key`
    - `ORAFO_IMAGE_PROTOCOL=minimax`
    - `ORAFO_IMAGE_RESPONSE_FORMAT=base64`
    - `ORAFO_IMAGE_EDIT_ENDPOINT=http://127.0.0.1:8799/api/v3/images/generations`
    - `ORAFO_IMAGE_EDIT_MODEL=doubao-seedream-5-0-pro-260628`
    - `ORAFO_IMAGE_EDIT_PROTOCOL=seedream-5-pro`
    - `ORAFO_IMAGE_EDIT_API_KEY=mock-key`
    - `ORAFO_ALLOW_HTTP_PROVIDER=true`
    - `ORAFO_DEV_CAP_IMAGES=0`
  - 开发档在 `ORAFO_DEV_CAP_IMAGES` 未设置时设为 `80`。

- [ ] **Step 1: 写失败测试**
  - `png.test.mjs`：输出以 PNG 签名开头；IHDR 的宽高与参数一致；每个块的 CRC 正确；IDAT 解压后的长度为 `height × (1 + width × 3)`。
  - `mock-providers.test.mjs`：`port: 0`，`slowMs: 50`。
    - MiniMax 请求返回的 base64 能解出请求宽高的 PNG。
    - `[[fail-once]]` 第一次拒绝、第二次成功。
    - `[[slow]]` 至少延迟 50 ms。
    - Seedream 返回请求尺寸的 PNG。
    - `requests()` 记下每次请求，`reset()` 后清空。
- [ ] **Step 2: 运行** `node --test scripts/lib/png.test.mjs scripts/mock-providers.test.mjs`，预期 FAIL。
- [ ] **Step 3: 实现**两个模块与 `dev.mjs` 改动。
- [ ] **Step 4: 运行**同上，预期 PASS；`node --test scripts/lib/env-file.test.mjs` 仍通过。
- [ ] **Step 5: 联调**：
  - 重启测试档：先结束现有的 8791/5174 进程，再运行 `node scripts/dev.mjs --profile test`。
  - 用一段一次性 Node 脚本完成：登录测试账号（测试工作室 / orafo-test-pass）→ 建 narrative 项目 → 对第一个分镜 `POST /runtime/runs`（image、delegate、size `1536x864`、budget `{maxSteps:1,maxImages:1}`）→ 轮询到 `succeeded`。
  - 快照里该分镜多一张未采用的候选，文件能下载且是 1536×864 的 PNG。
  - 再用 Task 4 的 `referenceAssetIds` 跑一次，`/__mock/requests` 的 seedream 记录 `images` 为 1。
- [ ] **Step 6: 检查点** 列出改动文件。

### Task 6: 适配层：候选、采用与参考图（纯函数）

**Files:**
- Modify: `web/lib/studio.ts`：
  - `StoryCard`、`Shot` 加 `takeId?: string`。
  - `Project` 加 `references?: ProjectReference[]`。
  - 导出 `type ProjectReference = { entityId: string; takeId: string; assetId: string; url: string }`。
  - `duplicateNodes` 复制出的卡片 `image: ''`，不带 `takeId`。
- Modify: `web/lib/orafo/types.ts`（`TakeRow` 加 `createdAt: string; label?: string; provenance?: Record<string, unknown> | null`）
- Modify: `web/lib/orafo/mapping.ts`、`web/lib/orafo/diff.ts`、`web/lib/orafo/fixtures.ts`、`web/scripts/test-studio.mjs`
- Test: `web/lib/orafo/mapping.test.ts`、`web/lib/orafo/diff.test.ts`

**Interfaces:**
- Produces（`mapping.ts`）：`TAG.reference = "orafo:reference"`。
- Produces：`type Candidate = { takeId: string; entityId: string; assetId: string; url: string; createdAt: number; selected: boolean; origin: "generated" | "upload"; runId?: string; prompt?: string; size?: string; referenceAssetIds?: string[] }`。
- Produces：`snapshotCandidates(snapshot: Snapshot): Record<string, Candidate[]>`。
  - 只收素材为图片的候选，按 `createdAt` 从新到旧。
  - `origin`：provenance 有 `runId` 为 `"generated"`，否则为 `"upload"`。
  - `prompt`、`size`、`referenceAssetIds` 取自 provenance。
- Produces：`SyncIndex.takes: Record<string, { revision: number; entityId: string; selected: boolean }>`，包含全部候选。
- Produces（`snapshotToProject`）：
  - 卡片的 `takeId` 是该实体已采用的图片候选 id，没有则为 `""`；`image` 规则同 M0。
  - `project.references`：取同时满足以下条件的实体，按实体创建时间从旧到新，每个映射为 `{ entityId, takeId, assetId, url }`：
    - 类型为 `reference`
    - `properties.tags` 含 `orafo:reference`
    - 有画布摆放
    - 有已采用的图片候选
  - 这些参考图实体不进卡片，也不算 hidden。
- Produces（`planCommands`）：已知实体的 `takeId` 前后不同时：
  - 新值非空，且是该实体的候选：发 `take.select { id }`，`expected` 含该候选与实体的版本，`entityIds: [实体]`，`refetchAfter: true`。
  - 新值为空，且索引里该实体有已采用候选：发 `take.clear { entityId }`，`expected` 含实体与每个已采用候选的版本，`refetchAfter: true`。
  - 新值不是该实体的候选：不发命令。
  - 采用类命令排在 `entity.update` 之后、关系增删之前。
  - 只有 `image` 变化时不发命令（同 M0）。
- Produces：`createEntityCommand(project: Project, cardId: string): PlannedCommand | null`。规则同内部 `createCommand`，供 Task 7 为虚拟卡片强制建实体；卡片不存在时返回 null。

- [ ] **Step 1: 写测试**（fixtures 加：两张候选，一张已采用一张未采用，provenance 含 `runId`/`prompt`/`size`；一张上传候选；一个参考图实体）。
  - mapping：`takeId` 与 `image` 来自已采用候选；`snapshotCandidates` 的顺序、`origin`、`prompt`/`size`；`references` 的提取，且参考图实体不出现在卡片里；`index.takes` 完整。
  - diff：
    - 采用发 `take.select`，并带两个版本。
    - 清空发 `take.clear`。
    - 别的实体的候选 id 不发命令。
    - 只改 `image` 不发命令。
    - 同一张卡既改描述又采用时，`entity.update` 在 `take.select` 之前。
  - `test-studio.mjs` 加断言：`duplicateNodes` 复制出的卡片 `image === ''` 且没有 `takeId`。
- [ ] **Step 2: 运行** `npx vitest run lib/orafo/mapping.test.ts lib/orafo/diff.test.ts`（cwd `web`），预期 FAIL。
- [ ] **Step 3: 实现**。
- [ ] **Step 4: 运行**同上，以及 `node scripts/test-studio.mjs`、`npx tsc --noEmit`，预期全部通过。
- [ ] **Step 5: 检查点** 列出改动文件。

### Task 7: 同步加固、上传与参考图接口

**Files:**
- Modify: `web/lib/orafo/sync.ts`、`web/lib/orafo/store.ts`、`web/lib/orafo/projects.ts`、`web/lib/orafo/mapping.ts`（`snapshotCandidates` 排除 `status === "rejected"`）
- Create: `web/lib/orafo/images.ts`、`web/lib/orafo/rebase.ts`
- Test: `web/lib/orafo/sync.test.ts`、`web/lib/orafo/store.test.ts`、`web/lib/orafo/images.test.ts`、`web/lib/orafo/rebase.test.ts`、`web/lib/orafo/mapping.test.ts`

**Interfaces:**
- Consumes：Task 6 的 `SyncIndex.takes`、`createEntityCommand`、`TAG.reference`。
- Produces（`sync.ts`）：
  - `SyncDeps.onSnapshot?: (snapshot: Snapshot) => void`：同步层每次读到快照都调用。
  - `ProjectSync.refresh(): Promise<void>`：先等当前发送结束；有未发编辑时先发出，再读快照，且不 `onRemote`；没有时读快照并 `onRemote`。
  - `ProjectSync.ensureEntity(cardId: string): Promise<void>`：先 `flush`；卡片仍是虚拟卡片（`index.virtual`）时，用 `createEntityCommand` 发出建实体命令，再读快照。
- Produces：发送时用 `resolveExpected(index, command)` 替换 `expected`：凡是索引里有的 id（实体、画布摆放、关系、候选、brief、项目、制作说明），一律取当前版本。这样同一批命令里先改文字再采用，不会因版本过期失败。
- Produces：`applyResult` 更新 `index.takes` 的版本。`take.select` 成功后，该实体其他候选 `selected=false`、本候选 `true`；`take.clear` 成功后，该实体全部为 `false`。
- Produces（`rebase.ts`）：`rebaseProject(base: Project, target: Project, remote: Project): Project`，三方合并、按字段处理。
  - `base` 是待发编辑所基于的已同步版本（`state.project`），`target` 是待发编辑，`remote` 是刚读到的最新快照。
  - 卡片字段（`title`、`prompt`、`position`、`duration`、`movement`、`characters`、`scenes`、`takeId`、`image`；`image` 跟随 `takeId`）：`target` 与 `base` 不同的取 `target`，否则取 `remote`。
  - 项目字段（`title`、`favorite`、`kind`、`style`、`ratio`、`prompt`、`workbook` 的每个键）用同样的规则。
  - `target` 新增的卡片保留；`target` 删除的卡片删除；`remote` 新增的卡片保留。
  - 分镜顺序：用户在 `target` 里改了顺序时，用 `target` 的顺序，再把 `remote` 新增的分镜接在后面；否则用 `remote` 的顺序。
  - 用户没碰过的采用状态永远取 `remote`，所以重放绝不会替用户发出 `take.select` 或 `take.clear`（R2）；另一个标签页改过、而本页没改的字段也不会被覆盖。
- Produces：版本冲突重放。
  - 一次 drain 里第一次遇到 `revision_conflict` 时：重新读快照，用 `rebaseProject(旧 state.project, 目标, 新快照映射出的 project)` 得到新目标，按最新版本重新计划并继续发送。
  - 同一次 drain 第二次冲突，才走 M0 的“载入最新版本并提示”。
- Produces：`flushNow`（关页面时一次性并发发出）里，如果同一实体还有别的命令，就不发该实体的 `take.select`/`take.clear`。两条命令守同一个实体版本，并发时必有一条被拒；保住文字编辑，采用留到下次手动重做。
- Produces：`snapshotCandidates` 排除 `status === "rejected"` 的候选。
- Produces：`onSnapshot` 收到的快照，必须就是同步索引所依据的那一份。候选栏和索引来自同一份快照，采用时索引里一定有这个候选。
- Produces（`projects.ts`）：`uploadAsset(projectId: string, input: { branchId: string; entityId?: string; file: Blob; name: string }): Promise<{ asset: AssetRow; take: TakeRow | null; entityId: string }>`。multipart 字段为 `file`、`branchId`、`entityId`，`Idempotency-Key` 随机生成。
- Produces（`images.ts`）：`prepareImageUpload(file: File): Promise<File>`。
  - PNG、JPEG、GIF 原样返回。
  - WebP、AVIF 用 `createImageBitmap` 加 canvas 转成 PNG，文件名改为 `.png`。
  - 其他类型抛 `Error("请选择 JPG、PNG、GIF、WebP 或 AVIF 图片")`；超过 20 MB 抛 `Error("图片不能超过 20 MB")`。
- Produces（`store.ts`）：
  - `refresh(projectId)`、`ensureCard(projectId, cardId)`。
  - `uploadToCard(projectId, cardId, file: File): Promise<{ takeId: string; url: string }>`：依次 `ensureCard` → `uploadAsset` 带 `entityId` → `refresh`。
  - `addReference(projectId, file: File): Promise<void>`：依次 `flush` → `entity.create { type: "reference", title: "参考图", properties: { tags: ["orafo:reference"] }, x: -100000, y: -100000 }` → `uploadAsset` 带该 `entityId` → `take.select` 该候选 → `refresh`。
  - `removeReference(projectId, entityId): Promise<void>`：对该实体的摆放发 `board.item.delete`，再 `refresh`。
  - `snapshot(projectId): Snapshot | undefined`：返回最近一次快照。
  - `createStore` 的 deps 增加可选 `onSnapshot(projectId, snapshot)`。

- [ ] **Step 1: 写失败测试**
  - sync (a) 同一计划里对同一实体先 `entity.update` 再 `take.select`，第二条的实体版本等于第一条返回的版本。
  - sync (b) `project.update` 第一次返回 409 `revision_conflict`、第二次成功：新名称保存成功，`onError` 没有被调用。
  - sync (c) 连续两次冲突：沿用 M0 行为，提示“内容已在别处更新，已载入最新版本”。
  - sync (d) 有未发编辑时 `refresh`：先发编辑、再读快照，不 `onRemote`；没有时 `onRemote` 一次；两种情况都调用 `onSnapshot`。
  - sync (e) 对虚拟分镜 `ensureEntity`：以占位 id 发 `entity.create`，随后读快照。
  - sync (f) `applyResult` 对两种采用命令的 `selected` 处理。
  - sync (g) `flushNow` 时同一张卡既改描述又采用：发出 `entity.update`，不发 `take.select`；只有采用时照常发出。
  - rebase：
    - 只改了描述：取 `target` 的描述，其他字段取 `remote`。
    - `remote` 上采用变了、`target` 没碰采用：结果的 `takeId`/`image` 取 `remote`。
    - 两边都改了同一字段：取 `target`。
    - `target` 新增的卡片和 `remote` 新增的分镜都保留。
    - `target` 删除的卡片不出现。
    - 用户改了分镜顺序：用 `target` 顺序，`remote` 新分镜接在后面。
  - mapping：`status` 为 `rejected` 的候选不出现在 `snapshotCandidates` 里。
  - store：`uploadToCard` 的调用顺序与 `entityId`；`addReference` 依次发出建实体、上传、采用。用 `vi.mock("./projects")`。
  - images：拒绝不支持的类型和超过 20 MB 的文件（Node 环境用全局 `File` 构造）。
  - 调整 M0 测试 “only blames someone else for genuine revision conflicts” 以符合重放规则。
- [ ] **Step 2: 运行** `npx vitest run lib/orafo/sync.test.ts lib/orafo/store.test.ts lib/orafo/images.test.ts lib/orafo/rebase.test.ts lib/orafo/mapping.test.ts`，预期 FAIL。
- [ ] **Step 3: 实现**。
- [ ] **Step 4: 运行** `npx vitest run` 与 `npx tsc --noEmit`，预期全部通过。
- [ ] **Step 5: 检查点** 列出改动文件。

### Task 8: 生成客户端与制作状态

**Files:**
- Create: `web/lib/orafo/runtime.ts`、`web/lib/orafo/runtime.test.ts`
- Create: `web/lib/orafo/production.ts`、`web/lib/orafo/production.test.ts`、`web/lib/orafo/use-production.ts`
- Modify: `web/lib/orafo/store.ts`、`web/lib/orafo/http.ts`、`web/lib/orafo/http.test.ts`、`web/lib/orafo/mapping.ts`（导出 `snapshotReferences`）、`web/lib/orafo/sync.ts`、`web/lib/orafo/sync.test.ts`（冲突重放次数）

**Interfaces:**
- Consumes：Task 6 的 `Candidate`、`snapshotCandidates`；Task 7 的 `store.refresh`、`store.ensureCard`、`onSnapshot`；Task 3、Task 4 的接口形状。
- Produces（`runtime.ts`）：
  - `type RunRow = { id: string; state: string; planRevision: number; modality: string; goal: string; size?: string; reason?: string; scope: { projectId: string; branchId?: string; objectIds?: string[] }; result?: { artifactRefs?: string[] } | null; referenceAssetIds?: string[]; createdAt: string; updatedAt: string }`。
  - `type Capability = { id: string; modality?: string; model?: string; available: boolean }`。
  - `type Usage = { caps: { images: number | null }; used: UsageTotals; project: UsageTotals | null }`，其中 `UsageTotals = { images: number; videoSeconds: number; speechSeconds: number; textTokens: number }`。
  - `TERMINAL_STATES = ["succeeded","failed","cancelled","interrupted"]`。
  - `createImageRun(input: { id: string; projectId: string; branchId: string; targetObjectId: string; goal: string; size: string; referenceAssetIds: string[] }): Promise<RunRow>`：
    - 发 `POST /runtime/runs`，请求体为 `{ id, projectId, branchId, targetObjectId, goal, modality: "image", mode: "delegate", size, budget: { maxSteps: 1, maxImages: 1 } }`；`referenceAssetIds` 非空时才带。
    - 网络错误（status 0）用同一个 `id` 重发一次。
  - `listRuns(projectId, branchId): Promise<RunRow[]>`：`GET /runtime/runs?projectId=&branchId=`，取响应的 `runs`。
  - `cancelRun(run: RunRow): Promise<void>`：`POST /runtime/runs/{id}/inputs`，请求体 `{ messageId: <uuid>, kind: "cancel", expectedPlanRevision: run.planRevision }`。
  - `getCapabilities(): Promise<Capability[]>`。
  - `getUsage(projectId?: string): Promise<Usage>`。
  - `imageSize(ratio: string, kind: NodeKind): string`：按 Global Constraints 尺寸表，人物卡固定 `864x1152`，未知画幅用 `1536x864`。
  - `imagePrompt(project: Project, cardId: string): string`：
    - 拼法：``${project.style}风格。`` + 人物卡加“人物设定图，”、场景卡加“场景设定图，”、分镜卡不加 + 卡片描述（去空白后为空时用标题）。
    - 截到 1500 字；描述和标题都为空时返回 `""`。
  - `describeFailure(reason?: string): string`：`reason` 形如 `CODE: message`，只按 `CODE` 映射，文案逐字如下：
    - `PROVIDER_NOT_CONFIGURED`：出图模型还没有配置。在 backend/.env.local 填好后重新运行 npm run dev。
    - `DEV_CAP_REACHED`：已达到开发期出图上限。需要继续时调高 backend/.env.local 里的 ORAFO_DEV_CAP_IMAGES。
    - `CONTROL_UNSUPPORTED`、`IMAGE_REFERENCE_SIZE_UNSUPPORTED`、`IMAGE_REFERENCE_ORIENTATION_UNSUPPORTED`：这个画幅暂不支持出图，换一个画幅再试。
    - `IMAGE_PROMPT_TOO_LONG`、`IMAGE_REFERENCE_PROMPT_INVALID`：画面描述太长或包含不支持的内容，改短一些再生成。
    - `IMAGE_REFERENCE_INPUT_INVALID`、`IMAGE_REFERENCE_CONFIGURATION_INVALID`、`IMAGE_REFERENCE_CONFIGURATION_CHANGED`：参考图不可用，换一张或去掉参考图后再试。
    - `CAPABILITY_UNAVAILABLE`：参考图出图还没有配置，去掉参考图即可直接出图。
    - `PROVIDER_OUTCOME_UNKNOWN`、`PROVIDER_RECONCILE_REQUIRED`：模型没有明确回应，结果未知。为避免重复计费没有自动重试，可以稍后手动重试。
    - 以 `OUTPUT_` 开头，以及 `PROVIDER_RESPONSE_INVALID`、`PROVIDER_RESPONSE_INCOMPLETE`：模型返回的图片不可用，可以重试。
    - `REQUEST_INVALID`：请求参数不正确。可以重试；一直失败时检查画面描述。
    - `network`：暂时连不上本机服务，确认 npm run dev 在运行后重试。
    - 其他有 `CODE` 的：生成没有成功（`CODE`），可以重试。
    - 没有 `CODE`：生成没有成功，可以重试。
  - `generationBlocker(capabilities: Capability[] | undefined, input: { references: number }): string | null`：
    - 能力列表未载入时返回 null。
    - `image.generate` 不可用：返回“出图模型还没有配置：在 backend/.env.local 填好 ORAFO_IMAGE_* 后重新运行 npm run dev”。
    - `references > 0` 且 `image.multireference` 不可用：返回“参考图出图还没有配置；去掉参考图即可直接出图”。
- Produces（`production.ts`）：
  - `type CardStatus = "queued" | "running" | "unknown" | "failed" | "new" | null`。
  - `type CardView = { status: CardStatus; active: number; failures: { runId: string; message: string }[]; unknown: { runId: string; message: string }[]; candidates: Candidate[]; unseen: number; cancelledRunIds: string[] }`。
  - `type ProductionSummary = { running: number; failed: number; waiting: number; items: { cardId: string; kind: "running" | "failed" | "waiting"; runIds: string[]; count: number; message?: string }[] }`。
  - `type ProductionDeps = { projectId: string; branchId: string; api: Pick<typeof import("./runtime"), "createImageRun" | "listRuns" | "cancelRun">; refresh: () => Promise<void>; ensure: (cardId: string) => Promise<void>; storage?: Pick<Storage, "getItem" | "setItem">; pollMs?: number; slowPollMs?: number }`，`pollMs` 默认 1500，`slowPollMs` 默认 15000。
  - `class ProjectProduction`，方法：
    - `constructor(deps: ProductionDeps)`
    - `setSnapshot(snapshot: Snapshot): void`：用 `snapshotCandidates` 和 `snapshotReferences` 更新候选与参考图。候选栏和参考图一律从这里读，不读 `project.references`：有未发编辑时 `refresh` 不更新画面上的 project。
    - `references(): ProjectReference[]`：最近一次快照里的项目参考图，从旧到新。
    - `start(): Promise<void>`：读一次任务列表，按需开始轮询。
    - `generate(input: { cardId: string; goal: string; size: string; referenceAssetIds: string[]; count: number }): Promise<void>`
    - `retry(runId: string): Promise<void>`
    - `dismiss(runId: string): void`
    - `cancel(cardId: string): Promise<void>`
    - `markSeen(cardId: string): void`
    - `card(cardId: string): CardView`
    - `summary(): ProductionSummary`
    - `subscribe(listener: () => void): () => void`
    - `dispose(): void`
  - 状态归类：
    - `queued`：排队。
    - `running`、`cancel_requested`、`pausing`：进行中。
    - `waiting_external`：结果未知，进 `unknown`，按 `slowPollMs` 轮询。
    - `failed`、`interrupted`、`waiting_input`、`waiting_approval`、`paused`：失败，进 `failures`，文案用 `describeFailure`。
    - `cancelled`：不算失败，它的 id 进 `cancelledRunIds`。
  - 只看 `modality=image` 且 `scope.objectIds[0]` 为该卡片的任务。
  - 已忽略的任务存 localStorage `orafo:dismissed:<projectId>`（最多 200 个）；已看标记存 `orafo:seen:<projectId>`，记录每张卡片最新已看候选的 `createdAt`。
  - `unseen` = 未采用、且比已看标记新的候选数。
  - 角标优先级：进行中 > 排队 > 结果未知 > 失败 > 有新候选。
  - `summary()`：
    - `running` = 全部卡片的进行中加排队任务数。
    - `failed` = 失败加结果未知的任务数（已忽略的不算）。
    - `waiting` = 全部卡片的 `unseen` 之和。
    - `items` 每张卡片每类一项：`kind: "running"` 列进行中加排队；`"failed"` 列失败加结果未知，`message` 取最新一条的文案；`"waiting"` 的 `count` 为 `unseen`。
- Produces（`store.ts`）：`production(projectId): ProjectProduction`。
  - 第一次调用时创建，deps 接 `runtime.ts`、`store.refresh`、`store.ensureCard` 和该项目的 `branchId`。
  - 创建时用最近一次快照调用 `setSnapshot`，之后每次读到快照都调用；随该项目的同步一起释放。
- Produces（`mapping.ts`）：`snapshotReferences(snapshot: Snapshot): ProjectReference[]`。规则同 Task 6 的 `project.references`，`snapshotToProject` 改为调用它。
- Produces（`http.ts`）：响应体是运行时的外层格式 `{"error":{"code","message"}}` 时，`OrafoApiError` 的 `code` 与 `message` 从 `error` 里取，`message` 去掉开头的 `CODE: ` 前缀；顶层格式保持不变。
- Produces（`sync.ts`）：每一批待发编辑最多重放 3 次冲突，第 4 次才走 M0 的“载入最新版本并提示”。从 `pending` 取出新的一批时，计数清零。这样即使生成结果接连入库、项目版本不断加 1，改项目名也能保存（R4）。
- Produces（`use-production.ts`）：`useProductionVersion(production?: ProjectProduction): number`。用 `useSyncExternalStore` 订阅，每次变化返回新的数字。

- [ ] **Step 1: 写失败测试**（假 api 与 `vi.useFakeTimers()`）。
  - runtime (a) `createImageRun` 的请求体形状与 `budget`。
  - runtime (b) 网络错误时以同一个 `id` 重发一次。
  - runtime (c) `describeFailure` 覆盖上表每一行、未知代码和空值。
  - runtime (d) `imageSize` 覆盖 7 个画幅、人物卡与未知画幅。
  - runtime (e) `imagePrompt` 的三种卡片与空描述。
  - runtime (f) `generationBlocker` 的三种情况。
  - production (a) `count: 2`：先 `ensure`，再发两次 `createImageRun`，id 不同，`goal`/`size`/`targetObjectId`/`referenceAssetIds` 相同；卡片立即为 `queued`。
  - production (b) 有未结束任务时按 `pollMs` 轮询；某任务变为 `succeeded` 时 `refresh` 调用一次；全部结束后停止轮询。
  - production (c) 新实例 `start()`：只调 `listRuns` 一次就恢复状态，不调 `createImageRun`。
  - production (d) 两个任务一败一成：`card()` 同时给出一条失败和候选；`retry(failedId)` 只发一个新任务，参数与失败任务相同，原失败任务被忽略，重建实例后依旧被忽略。
  - production (e) `cancel(cardId)` 只对未结束的任务调 `cancelRun`。
  - production (f) `unseen` 计数；`markSeen` 后为 0，重建实例后依旧为 0。
  - production (g) `waiting_external`：状态为 `unknown`，改按 `slowPollMs` 轮询。
  - production (h) `createImageRun` 返回 409 `CAPABILITY_UNAVAILABLE`：该卡出现对应失败文案，其他卡片不受影响。
  - production (i) `setSnapshot` 之后，`references()` 与 `card(id).candidates` 都来自这份快照。
  - http：`{"error":{"code":"CONTROL_UNSUPPORTED","message":"CONTROL_UNSUPPORTED: 这个画幅暂不支持出图"}}` 解析为 `code: "CONTROL_UNSUPPORTED"`、`message: "这个画幅暂不支持出图"`。
  - sync：同一批编辑里 `project.update` 连续冲突 3 次后第 4 次发送成功，名称保存且 `onError` 未被调用；连续冲突 4 次时走 M0 行为。
- [ ] **Step 2: 运行** `npx vitest run lib/orafo/runtime.test.ts lib/orafo/production.test.ts`，预期 FAIL。
- [ ] **Step 3: 实现**。
- [ ] **Step 4: 运行** `npx vitest run` 与 `npx tsc --noEmit`，预期全部通过。
- [ ] **Step 5: 检查点** 列出改动文件。

### Task 9: 卡片上的生成、候选与采用

**Files:**
- Create: `web/components/canvas/candidate-preview.tsx`
- Modify: `web/components/canvas/canvas-node.tsx`、`web/components/canvas/canvas-composer.tsx`、`web/components/workbench.tsx`、`web/app/page.tsx`、`web/app/globals.css`、`web/lib/orafo/http.ts`、`web/lib/orafo/http.test.ts`

**Interfaces:**
- Consumes：Task 6 `Candidate`、`takeId`、`references`；Task 8 `ProjectProduction`、`CardView`、`useProductionVersion`、`imagePrompt`、`imageSize`、`generationBlocker`、`getCapabilities`。
- Produces：
  - `Workbench` 新增 props `production?: ProjectProduction`、`capabilities?: Capability[]`。
  - `CanvasNode` 新增 props `view?: CardView`、`isOld?: (candidate: Candidate) => boolean`、`onAdopt?: (candidate: Candidate) => void`、`onOpenCandidate?: (candidate: Candidate) => void`、`onRetryFailed?: () => void`、`onCancelRuns?: () => void`、`generateBlocked?: string | null`。
  - `CanvasComposer` 新增 props `count?: number`、`onCount?: (count: number) => void`、`generateBlocked?: string | null`。
  - `CandidatePreview({ candidate, adopted, old, cancelled, onAdopt, onOpenChange })`。
  - `http.ts`：响应 `code` 为 `command_rejected`、且 `details.commandAdmission.code` 是字符串时，`OrafoApiError.code` 改用这个内层码（例如 `revision_conflict`、`undo_conflict`、`invalid_argument`、`scope_mismatch`），`details` 原样保留。`take.select` 和 `take.clear` 的永久拒绝都是这种形状，内层才是真正原因；不解开的话，同步层认不出版本冲突，不会重放，提示也变成“保存失败”。`revision_required` 本身就是顶层码。先写失败测试再改。

界面规则（文案逐字）：
- 角标在卡片右上角，显示其一：`排队中`、`生成中`、`结果未知`、`失败`、`{n} 张新候选`。优先级同 Task 8。
- 候选栏：
  - 卡片是当前卡片且有候选时，显示在卡片底部：最多 6 个缩略图（从新到旧），多出部分显示 `+{n}`。
  - 已采用的缩略图加描边，并写“已采用”。
  - 缩略图角上的小标签：`基于旧版本`（`isOld` 为真）、`取消前完成`（候选的 `runId` 在 `cancelledRunIds` 里）、`上传`（`origin` 为 upload）。
  - 悬停出现“采用”按钮；点缩略图打开大图预览。
- 大图预览（Dialog）：大图、上面的标签、生成时间（`M月D日 HH:mm`），以及按钮“采用”；已采用时按钮禁用并显示“已采用”。候选带 `referenceAssetIds` 时加一行“用了 {n} 张参考图”（验收 A-05 的“制作记录里可以查到”）。
- `isOld`：`candidate.prompt` 存在且不等于 `imagePrompt(当前项目, 卡片)`。
- 采用：`commit(updateNode(project, cardId, { takeId: candidate.takeId, image: candidate.url }))`，toast “已采用”；撤销走现有撤销栈。
- 去掉画面（右键菜单与 Composer 的 ×）：`commit(updateNode(project, cardId, { takeId: '', image: '' }))`。
- 生成按钮：
  - 非剧本卡片：空卡显示“生成”；有画面且为当前卡片时显示“再生成”。
  - `generateBlocked` 非空时禁用，并用 `title` 显示原因。
  - `imagePrompt` 为空时 toast “先写画面描述”。
- 右键菜单：有进行中任务显示“取消生成”，否则显示“生成”；有失败时加“重试失败的”；有采用时显示“去掉画面”。
- Composer Prompt 页：非剧本卡片在风格、画幅旁加“{n} 张”下拉（1–4）。张数存 localStorage `orafo:count`，默认 2；“生成画面”按钮改为“生成 {n} 张”。
- 生成：调用 `production.generate({ cardId, goal: imagePrompt(project, cardId), size: imageSize(project.ratio, kind), referenceAssetIds: production.references().slice(-3).map(item => item.assetId), count })`，toast “已开始生成 {n} 张”。
- 多选生成（G 键、Prompt 页发送、更多 → 生成空画面）：
  - 只算非剧本卡片，合计 = 卡片数 × 张数。
  - 合计大于 4 时先弹 AlertDialog：标题“确认生成数量”，正文“将为 {cards} 张卡片各生成 {count} 张，共 {total} 张图片。”，按钮“取消”“开始生成”。
  - 剧本卡片仍走原文字助手（保持“暂时不可用”提示）。
- 当前卡片切换时调用 `production.markSeen(cardId)`。
- `applyImage` 不再把人物和场景的图带给关联分镜。
- `page.tsx`：
  - 登录后调用 `getCapabilities()`，窗口重新获得焦点时再取一次。
  - 给 Workbench 传 `production={storeRef.current?.production(project.id)}` 与 `capabilities`。
  - 卡片的 `generateBlocked` 用 `generationBlocker(capabilities, { references: production.references().length })`。

- [ ] **Step 1: 实现**组件与接线。
- [ ] **Step 2: 运行** `npx tsc --noEmit`、`npx vitest run`、`node scripts/test-studio.mjs`，预期全部通过。
- [ ] **Step 3: 测试档手动验证**（Task 5 的模拟供应商）：
  - 对模板分镜点“生成”，角标出现“生成中”，随后出现 2 张带 MOCK 字样的候选。
  - 采用一张后卡片显示该图；点顶栏撤销，卡片变空；刷新页面后仍为空，候选仍在。
  - 截图保存到 `e2e/test-results/m1-task9-*.png`。
- [ ] **Step 4: 检查点** 列出改动文件。

### Task 10: 上传图片与参考图

**Files:**
- Modify: `web/components/workbench.tsx`、`web/components/canvas/canvas-composer.tsx`、`web/components/canvas/canvas-node.tsx`、`web/app/page.tsx`、`web/app/globals.css`

**Interfaces:**
- Consumes：Task 7 的 `prepareImageUpload`、`store.uploadToCard`、`store.addReference`、`store.removeReference`；Task 8 的 `production.references()`、`production.card(id).candidates`。
- Produces：`Workbench` 新增 props `onUpload?: (cardId: string, file: File) => Promise<{ takeId: string; url: string }>`、`onAddReference?: (file: File) => Promise<void>`、`onRemoveReference?: (entityId: string) => Promise<void>`。

界面规则（文案逐字）：
- 拖图到卡片、粘贴、选文件上传：
  - 依次 `prepareImageUpload` → `onUpload`。上传期间卡片角标显示“上传中”。
  - 卡片当前没有采用画面：上传完成后立即采用（走 `commit`，可撤销）。
  - 卡片已有采用画面：进候选，toast “已加入候选”。
  - 剧本卡片：toast “剧本卡片不放图片”。拖到空白处：toast “把图片拖到一张卡片上”。
  - 失败时 toast 显示 `prepareImageUpload` 的错误，或“上传失败，可以重试”。
- 原有的“参考图”入口改名为“上传画面”，包括卡片空态的 +、右键“参考图”、Composer 的 + 按钮和选择弹窗：
  - 选择弹窗标题改为“画面”，列出本项目已有的图片（各卡片候选按 `assetId` 去重），另有按钮“上传图片”。
  - 选已有图片 = 取回该图文件后上传到目标卡片，规则同上。
- 生成用的参考图：
  - Composer Prompt 页（非剧本卡片）加“参考图”按钮，有参考图时显示数量。
  - 点开是 Popover：已有参考图的缩略图（每张带移除 ×，列表取 `production.references()`），以及“添加参考图”（选文件）。
  - 已有 3 张时禁用添加，提示“最多 3 张参考图”。
  - 添加调用 `onAddReference`，移除调用 `onRemoveReference`，成功后都 toast “参考图已更新”。
- 首页参考图：
  - 创建项目成功后，把首页附加的那张图作为项目参考图（`store.addReference`）。从 data URL 转成 Blob 后上传。
  - 新项目的 `cover` 不再用 data URL。

- [ ] **Step 1: 实现**。
- [ ] **Step 2: 运行** `npx tsc --noEmit`、`npx vitest run`，预期通过。
- [ ] **Step 3: 测试档手动验证**：
  - 拖一张 PNG 到空分镜，立即显示；刷新后仍在。
  - 再拖一张，进候选。
  - 加一张参考图后生成 1 张：`/__mock/requests` 的 seedream 记录 `images` 为 1。
  - 首页带参考图新建项目，Composer 里看得到这张参考图。
- [ ] **Step 4: 检查点** 列出改动文件。

### Task 11: 制作进度

**Files:**
- Create: `web/components/canvas/canvas-progress.tsx`
- Modify: `web/components/canvas/canvas-chrome.tsx`（`CanvasTopActions` 在“预览”左侧加一个 `progress?: ReactNode` 插槽）、`web/components/workbench.tsx`、`web/app/globals.css`、`web/lib/orafo/production.ts`、`web/lib/orafo/production.test.ts`

**Interfaces:**
- Consumes：Task 8 的 `ProductionSummary`、`CardView`、`cancel`、`retry`、`dismiss`、`useProductionVersion`。
- Produces：`ProgressPill({ summary, onOpen })` 与 `ProgressDrawer({ open, onOpenChange, summary, cardTitle, cardImage, onFocus, onCancel, onRetry, onDismiss })`，抽屉用 `@/components/ui/sheet`，从右侧滑出。

界面规则（文案逐字）：
- 胶囊：各段用“ · ”连接，顺序为“{n} 个生成中”（进行中加排队）、“{n} 个失败”（失败加结果未知）、“{n} 张待选”（新候选总数）。三项都为 0 时不显示。
- 抽屉：
  - 标题“制作进度”。分组依次为“进行中”“失败”“待选”，空组不显示。全部为空时显示“没有进行中的制作”。
  - 每行显示卡片缩略图、卡片名（`displayTitle`）和说明：进行中写“正在生成 {n} 张”，失败写失败文案，待选写“{n} 张新候选”。
  - 按钮：进行中“取消”；失败“重试”“忽略”；待选“查看”。
  - “结果未知”的重试先取消原来的任务再重新生成，避免未知的那次完成后又出一张。`production.retry` 对 `waiting_external` 先 `cancelRun`。取消失败时 toast “取消没有发出，可以再试一次”，不显示后端原始消息。卡片右键“取消生成”失败时用同一句。
  - 点击行或“查看”：关闭抽屉、选中并定位到该卡片（`focusNode`）、调用 `markSeen`。

- [ ] **Step 1: 实现**。
- [ ] **Step 2: 运行** `npx tsc --noEmit`，预期通过。
- [ ] **Step 3: 测试档手动验证**：
  - 用 `[[fail]]` 描述生成 1 张，胶囊显示“1 个失败”。
  - 打开抽屉点该行，画布定位到该卡片。
  - 点“重试”后胶囊变为“1 个生成中”。
- [ ] **Step 4: 检查点** 列出改动文件。

### Task 12: 设置里的模型能力与用量

**Files:**
- Create: `web/components/model-status.tsx`
- Modify: `web/app/page.tsx`（账号设置弹窗）、`web/components/workbench.tsx`（项目设置弹窗）、`web/app/globals.css`

**Interfaces:**
- Consumes：Task 8 的 `getCapabilities`、`getUsage`、`Capability`、`Usage`。
- Produces：`ModelStatus({ capabilities, usage })`。

界面规则（文案逐字）：
- 标题“模型能力”。六行依次为：
  - 文本：`text.generate`。
  - 图片：`image.generate`，副行“参考图出图”对应 `image.multireference`。
  - 图像编辑：`image.edit`。
  - 视频：`video.generate`。
  - 配音：`audio.tts`。
  - 识别：`audio.asr`。
- 每行状态：可用时写“可用 · {model}”（没有模型名时只写“可用”）；未配置时写“未配置”，副文案为“在 backend/.env.local 填写 ORAFO_{TEXT|IMAGE|IMAGE_EDIT|VIDEO|TTS|ASR}_* 后重新运行 npm run dev”。
- 用量：
  - 上限：写“开发期出图上限：已用 {used} / {cap} 张”；不限时写“已出图 {used} 张，不设上限”。
  - 累计：写“累计：视频 {s} 秒 · 配音 {m} 分钟 · 文本 {n} tokens”。
- 账号设置弹窗：在身份信息下方放 `ModelStatus`，每次打开时重新取能力与用量。
- 项目设置弹窗：底部加一行“本项目用量：图片 {n} 张 · 视频 {s} 秒 · 配音 {s} 秒 · 文本 {n} tokens”，打开时取 `getUsage(projectId)`。

- [ ] **Step 1: 实现**。
- [ ] **Step 2: 运行** `npx tsc --noEmit`，预期通过。
- [ ] **Step 3: 测试档手动验证**：设置里图片显示“可用 · image-01”，视频显示“未配置”；生成 2 张后，项目设置里图片计数加 2。
- [ ] **Step 4: 检查点** 列出改动文件。

### Task 13: 端到端测试与真实出图检查

**Files:**
- Create: `e2e/helpers.ts`（登录、新建项目、读写模拟供应商记录）、`e2e/m1-generation.spec.ts`
- Create: `backend/internal/gateway/live_image_test.go`（`ORAFO_LIVE_IMAGE_CHECK=1` 时才运行）、`scripts/live-image-check.mjs`

**Interfaces:**
- Consumes：Task 1–12 的全部接口；测试账号“测试工作室 / orafo-test-pass”。
- Produces：`npm run e2e` 覆盖下面 9 个场景。
- Produces：`node scripts/live-image-check.mjs`：
  - 从 `backend/.env.local` 读真实模型变量（不打印值），运行 `go test ./internal/gateway/ -run TestLiveImage -count=1`。
  - 用 MiniMax 生成 1 张 `864x1536`；用 Seedream 带 1 张参考图生成 1 张 `1536x656`。
  - 图片与 `summary.json`（模型、请求尺寸、解码尺寸、字节数、耗时）写入 `evidence/m1-live-image-20261014/`。
  - 共 2 张付费图。这条测试直接打网关，不经过用量账本，所以不会出现在 `provider_usage` 里。在 `summary.json` 里写明这两张按手工计入开发期 80 张上限，不要为了记账去改账本或再打一次。

场景（每个用新建项目，不改迁入的示例）：
1. 对模板分镜生成 2 张，出现 2 张候选后采用一张。刷新后仍采用；顶栏撤销后卡片变空；再刷新仍为空，候选仍是 2 张。
2. 描述含 `[[fail-once]]` 生成 2 张：卡片同时有 1 张候选和“失败”角标。点“重试失败的”后，模拟供应商对该描述共收到 3 次请求，卡片有 2 张候选。
3. 描述含 `[[slow]]` 生成 2 张，生成中刷新页面：角标仍为“生成中”；完成后有 2 张候选，模拟供应商对该描述只收到 2 次请求。
4. 描述含 `[[slow]]` 生成 2 张后立即“取消生成”：任务变为已取消；等 8 秒后，模拟供应商对该描述的请求数不再增加。
5. 制作进度：`[[fail]]` 生成 1 张，胶囊显示“1 个失败”。打开抽屉点该行，该卡片成为当前卡片。
6. 上传：给空分镜设置一张 PNG 文件，卡片立即显示；刷新后仍在。
7. 参考图：添加一张参考图后生成 1 张，模拟供应商的 seedream 记录 `images` 为 1。
8. 设置：图片显示“可用”，视频显示“未配置”。
9. 批量确认：选中 3 张分镜、张数 2，按 G 弹出“共 6 张图片”。点“取消”后，模拟供应商没有新请求。

- [ ] **Step 1: 写 `helpers.ts` 与 `m1-generation.spec.ts`**。
- [ ] **Step 2: 运行** `npx playwright test -c e2e/playwright.config.ts --reporter=line`，预期 9 个新场景加 M0 的 7 个全部通过；再加 `--repeat-each=2` 连跑一轮。
- [ ] **Step 3: 手动检查重启后端（验收 A-03）**：
  - 测试档里用 `[[slow]]` 描述生成 2 张，生成中结束测试档进程再重新启动 `node scripts/dev.mjs --profile test`。
  - 刷新页面后，每个任务要么完成并出现候选，要么显示失败或“结果未知”的可读原因；模拟供应商对该描述的请求不超过 2 次。
  - 把结果写进报告。
- [ ] **Step 4: 写 live 检查并运行一次** `node scripts/live-image-check.mjs`，确认两张图都能解码、尺寸正确。不要查 `provider_usage`，也不要为了记账重发。结果未知时不要再发一次。
- [ ] **Step 5: 检查点** 列出改动文件。
