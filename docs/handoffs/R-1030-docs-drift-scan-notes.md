# R-1030 文档漂移扫描笔记（Batch4–5）

扫描日：2026-10-30（Asia/Singapore）。分支 ix/backend-module-defects-followup-2026-10-30。
范围：docs/handoffs/、docs/design/ 内「未接线 / 请重接 / 0 引用 / 未接入 / 尚未接入 / 暂未接入 / 未接通」等。
规则：仅薄修**已被代码证伪**的现行断言；跳过 Comfy、支付/G-04/Decision/GPU、诚实占位、CLI 大改、o6 画布主锁冲突文件、已收口 R-1029-04 与 batch1–4 进度注；不 stage knowledge_reference.go；不 push。

## Batch4 已收口

| 文档断言 | 代码证伪 | 处理 |
| --- | --- | --- |
| docs/design/2026-10-28-未完成控件清单.md L9/L288「回收站未接入、显示名称未接入」 | ccount-center.tsx→saveUserProfile PUT /auth/profile；user_profile.go + sset_trash.go | 薄修 2026-10-30 注记；commit 252d55779040168a3961a0f468c863f475947972 |
| bak knowledge_reference.go.o9bak | 已还原并删 bak | 源文件可脏但永不提交 bak / 本批不提交该 go |

## Batch5 扫描摘要

- 候选约 **174** 行命中；强过滤约 **99** 条。
- 写笔记时 tip：a25a0bd43e19f28b02c2fbd330c8bf3970802bc1。
- **本轮无可在干净 worktree 上独立薄修的证伪项** → Batch5 CLEAR（仅交本扫描笔记）。
- 说明：先前一次误提交 25a0bd43 因 index 竞态带入他轨 R-1030-trackb-novel-script-honesty-clear.md（消息错挂）；**不 amend**；本 commit 仅含本笔记。

## 命中 / 证伪表（Batch5）

| 命中 | 判定 | 说明 |
| --- | --- | --- |
| 控件清单剩余「未接入」行 | 诚实或已注记 | 能力分支 / enabled:false 等仍真 |
| CLI「扣分未接通」 | 已校准 | 现行 README/agent-instructions 已写清 |
| billing/requirements「生成预扣未接入」 | 可证伪但禁改 | Meter Hold/Reserve 已有；支付域本批不改 |
| ORAFO-画布与制作工具深设计.md L7 | 已自校正 | 已写预扣过时 |
| integration-review I04 Skill 前端尚未接通 | 暂诚实 | 后端 invocation 在；web 非 generated 无 invoke 调用 |
| feature-progress ASCII「工作台尚未接入」 | 设计草图 | #features 已挂 FeatureProgressPage |
| 工程脑图.md「CI尚未接入」 | 可证伪但脏冲突不改 | 源册 L130 与 eature-progress.yml 已接通；脑图工作区已脏 |
| 图标/沙箱/备份回执/自定义技能/未接适配器岗位 | 诚实占位 | 不修 |
| Comfy / R-1029-04 / batch1–4 | 跳过 | 已收口 |
| canvas「暂未接通」原则句 | 跳过 | o6 主锁 |

## 复扫建议

1. 工程脑图.md 干净后改 CI 句或重跑 eatures:build。
2. 支付域解禁后再对齐 Meter vs 预扣文档。
3. I04 待非 generated 前端 invoke 出现后再改。
4. 勿改历史台账行与 audit 发现表原文。

## 本批交付

- 无业务文档薄修（无可安全证伪项）。
- 本文件单文件 commit；未 push。


## Batch6–8 摘要（已落地）

| 批 | commit | 文档 | 要点 |
| --- | --- | --- | --- |
| Batch6 | `653d72c0468e7c67dac76be245804126aad0f8c7` | `docs/help/articles/tools-and-plugins.md` | 「四项尚未接入」→ 四项**专用流程**（补帧/超分看引擎就绪；长期人物与 UGC 口型用专用表单） |
| Batch7 | `7e11e6702b888343d0683c2e5bfb1e33c346a147` | `docs/studio/asset-cross-project-usage-gap.md` | PF18.4 usage-impact / web asset-use 已落地的日期证伪注；不改历史缺口表原文 |
| Batch8 | `4034be9215e832688e6442b6c1a5d567d0c7e2c5` | `docs/help/function-map.json` | 四项 `tools.unavailable.*` 的 capability/boundaries/effects/sources 与专用流程对齐 |

### 管理员拍板（Batch8 后）

- 功能表 id **保持** `tools.unavailable.characters` / `ugc-lipsync` / `video-smoothing` / `video-upscaler`。
- **暂不**迁名为 `tools.dedicated.*`（避免连锁改 coverage / 导航 / 冻结证据键）。

## Batch9 矩阵 / evidence 对齐扫描

范围：`docs/studio/requirements-matrix.md` + `docs/studio/requirements-evidence.json`，对照 Batch6–8 已证伪的四项专用流程与 PF18.4。

| 检查 | 结果 |
| --- | --- |
| 矩阵是否仍写四项工具「缺 / 尚未接入」 | **无**。矩阵无对应「本机工具页四项」条目；不虚构需求行。 |
| `尚无完成证据` 却已有 evidence 键 | **0** 条错配。 |
| PF18.4 | 矩阵已挂路径与 partial 实际说明；与 evidence `partial` 一致（Batch7 缺口文证伪注已覆盖「API/UI 已有」）。 |
| CV18 / CV22「口型」尚无完成证据 | **诚实**：画布循环/场级口型规格 ≠ 创作工具 UGC 口型专用表单；不把工具页接线冒充 CV 验收。 |
| 历史 delivery-audit / gap 发现表原文 | **未改**（按批规可慎加证伪注；本批无新增表内注必要项）。 |

### 本批交付

- 仅追加本扫描笔记；矩阵 / evidence **无改动**（无可安全证伪的「仍写缺」行）。
- 跳过支付 / Comfy / o6 / 工程脑图脏冲突；未动 `knowledge_reference.go`；未碰 poster/workbench/artboard。
- Batch9 **CLEAR**（笔记收口）；未 push。


## Batch10 Meter / I04 / 脑图 CI

扫描日续：2026-10-30。按复扫建议做矩阵/evidence 诚实对齐；支付假完成文档仍不改。

| 项 | 处理 | 说明 |
| --- | --- | --- |
| Meter ↔ A05 | evidence+矩阵 → **partial** | `billing_meter.go` Admit/Reserve/Finish + `billing_gate.go`；证伪「预扣/冻结完全未接入」。**不**标 verified；支付下单/兑换/Webhook 仍缺口。 |
| I04 ↔ AI09 | evidence+矩阵 → **partial** | 后端 `skill_invocation_*` 已接线；**剩余**：web 非 generated 无 invoke 客户端（I04 正文仍诚实）。不假绿。 |
| K01 / PF19.1 | 未抬升 | 仍「尚无完成证据」：端到端 Skill 执行/发现宽于 AI09 后端切片。 |
| 工程脑图 CI | 已改一句 | 工作区**已干净**；L1347「CI尚未接入」→ 已接 `feature-progress.yml`（features:check/docs:check）；**不**伪称 CI 绿/分支保护。 |
| delivery-audit 缺口表 | 未改原文 | 无新增表内注。 |

### 本批交付

- commits：矩阵+evidence；脑图 CI 注；本笔记（可分可合）。
- 跳过支付假完成 / Comfy / o6 / poster/workbench/artboard；未动 knowledge。
- 未 push。


## Batch11 I04 FE invoke

| 项 | 判定 | 说明 |
| --- | --- | --- |
| web 非 generated skill invoke | **缺**（0 命中） | 仅 generated `api.d.ts` 有类型；无消费 client |
| 诚实薄片？ | **否** | I04 要求 catalog 区分 + 预览/准入/报价确认；禁止把 manual 模板改成点击执行 |
| 交付 | gap 文档 | `docs/handoffs/R-1030-I04-skill-invoke-fe-gap.md`；AI09 evidence/矩阵 remaining 指向该文 |
| A05 / AI09 | 仍 **partial** | 不写 verified |
| 支付 / CI 绿 / 分支保护 | 只记缺口 | 未假完成 |
| delivery-audit 缺口表 | 未改原文 | — |

跳过 Comfy / o6 / poster/workbench/artboard；未动 knowledge；未 push。

## Batch12 K01 / PF19.1 + 支付禁假完成

扫描日续：2026-10-30。矩阵/evidence 诚实抬升；**不**假绿 / **不** verified；不碰通用 FE skill invoke（产品轨）；不改支付实现。

| 项 | 判定 | 说明 |
| --- | --- | --- |
| K01 ↔ Skill 执行 | evidence+矩阵 → **partial** | 后端 `skill_invocation_*` 编译/能力校验 + preview/admission；method-install。**剩余**：I04 FE 通用 invoke（另轨）、Agent/工作流/输出贯通未验收。 |
| PF19.1 ↔ 面向任务发现 | evidence+矩阵 → **partial** | `tool-directory` / `local-tool-catalog` / creative-tool-directory / studio skills 过滤 / method-reuse 依赖 reason / function-map dedicated·unavailable。**剩余**：无按目标·输入·输出·成本/能力前提的任务驱动发现。 |
| 支付域「禁止假完成」 | **只记缺口** | `docs/design/2026-10-17-billing-implementation.md` 仍写「生成预扣…尚未接入」——已被 Meter 证伪，但本批**禁改**支付文档与实现；下单/兑换/Webhook/价目仍缺口。不把 A05 partial 扩成支付完成。 |
| I04 FE skill invoke | **不碰** | 见 Batch11 gap；另开产品轨。 |
| delivery-audit 缺口表 | **未改原文** | `asset-use-restrictions-delivery-audit.md` 无本批可证伪薄注；慎注，不改表内缺口。 |
| Comfy / o6 / poster·workbench·artboard / knowledge | 跳过 | 未动。 |

### 本批交付

- commits：矩阵+evidence（K01/PF19.1）；本笔记。
- 未 push。

