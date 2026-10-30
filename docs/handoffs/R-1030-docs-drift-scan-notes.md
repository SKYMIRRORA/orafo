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
