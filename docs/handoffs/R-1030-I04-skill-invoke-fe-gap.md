# R-1030 I04 / AI09：前端 Skill invoke 缺口（可证伪）

扫描日：2026-10-30（Asia/Singapore）。分支 `fix/backend-module-defects-followup-2026-10-30`。
对照：Batch10 evidence/矩阵 AI09 partial（`832fc36b6`）；整合评审 I04（`docs/design/2026-10-23-system-integration-review.md`）。

## 结论（Batch11）

**不做**「点击即 POST skill-invocations」假接通。缺口大于诚实极小薄片：缺 installed-method 目录适配、预览/准入/报价确认 UI，且 I04 明确禁止为接通而把 manual 模板悄悄改成执行。

AI09 / A05 保持 **partial**，**不**写 `verified`。

## 可证伪扫描

| 断言 | 核法 | 2026-10-30 结果 |
| --- | --- | --- |
| web 非 generated 无 `skill-invocation` / `SkillInvocation` 客户端 | 对 `web/**/*.ts(x)` 排除 `node_modules` 与 `/generated/` 全文检索 | **0** 命中 |
| generated 仅有类型、无消费 | 同检索含 generated | 仅 `web/lib/orafo/generated/api.d.ts` |
| 主站「使用技能」仍走模板/建工程/manual | `web/app/page.tsx` `useSkill`；`skill-library` / `skill-detail`；`studio.ts` 静态 `skills[]` | `execution` 未标 installed-method；`isPromptTemplateSkill` 默认非 tool；`commitNew(...,'manual')` 路径仍在 |
| 后端 invocation 仍在 | `backend/internal/harness/skill_invocation_http.go` | preview / create / admission / inputs 路由仍挂 |
| 易混淆但非 I04 接通 | `method-reuse-center`、`product-visual` 的 install / product `/invocations` | 方法安装与商品视觉专链 ≠ 通用 `skill-invocations` 消费 |

## I04 验收相对缺口（诚实）

整合评审落点要求：catalog 区分 prompt-template vs installed-method、薄 client、预览不开跑、确认丢响应回原 invocation、阶段产物沿 Production/Run 回读。

当前仅有：静态模板技能库 + 后端 harness HTTP。中间层（目录适配、预览 UI、admission/报价确认、恢复）**整段缺失**，不是单文件 client stub 能诚实收口。

## 矩阵 / evidence

- AI09：继续 **partial**；本文件列入 evidence；remaining 指向本缺口。
- A05 Meter：不在本批抬升；仍 partial。
- 支付域 / CI 绿 / 分支保护：本批只记「仍为缺口」，不改业务文档假完成。

## 非目标

- 不改 payment / Comfy / o6 画布主锁 / poster/workbench/artboard
- 不 stage `knowledge_reference.go`
- 不 push
