# Track5 A21-N05 生产原回执 → P1-F 证据来源一致性（thin honesty）

- **时间**：2026-10-31 22:19 Asia/Singapore（UTC+8）
- **分支**：`mod5/a21-n05-receipt-evidence-consistency`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-a21-n05-20261031\orafo`
- **base**：A21-N02 TIP/HEAD `50fa65c81f7c37214b014f699c282f9780f4c0bc`（code tip `fbb20fa53`）
- **勿 push**；勿 ping Kane；勿 CloudAgent；勿 PR
- **Outcome**：**FIX tip**（本地）
- **STOP**：未启动 A22

## 语义（诚实；勿 invent）

| 概念 | 行为 |
|---|---|
| 生产原回执 | `runId` + 可选 `taskId` / `planId` / `artifactIds` / `refs`（来自 A20-N04 associate / local-production） |
| P1-F 证据来源 | BotTask：`taskId=id`；`status='review'`；可选 `resultRef?` / `openInAgent?`（只消费、不 invent、不接线 openInAgent） |
| `consistent` | 身份/refs 对齐且 status=review；**唯一**允许 consistency.`allowAcceptance=true` |
| `inconsistent` | status≠review / taskId 冲突 / resultRef 不在原回执身份集合；诚实阻断 |
| `missing_receipt` | 有审核证据、无原回执；**不得**从 UI invent 回执 |
| `missing_evidence` | 有原回执、无 P1-F 证据；**不得**把生产完成冒充审核完成 |
| `not_assessable` | 空白 RunID/taskId，或无可核对共享身份；≠ consistent |
| 双方皆缺 | `applicable=false`：不阻断纯 A21-N02 客观检查路径 |
| 组合门禁 | `gateAcceptanceWithEvidenceConsistency`：objective ∧ consistency（applicable 时） |

## resultRef 对齐规则

当 `resultRef` 存在时，必须命中原回执身份集合之一：

- 原样 `runId` 或 `run:{runId}`
- 原样 artifact id 或 `artifact:{id}`
- 原样 artifact `refs`（如 `asset:…` / `take:…`）

无 `resultRef` 时：要求原回执带 `taskId` 且与证据 `taskId` 相同；否则 `not_assessable`（不 invent 关联）。

`openInAgent` **永不**作为生产身份证明。

## 验收

| 项 | 位置 | Verdict |
|---|---|---|
| 原回执 ↔ P1-F 一致性 | `checkProductionReceiptEvidenceSourceConsistency` | **FIX** |
| missing / inconsistent / not_assessable 区分 | vitest | **FIX** |
| 与 A21-N02 allowAcceptance 组合 | `gateAcceptanceWithEvidenceConsistency` | **FIX** |
| local accept / workbench 薄接线 | `local-production.ts` accept(evidence?)；workbench `reviewEvidence?` | **FIX** |
| bot approve + 显式 receipt | `bot-accept-reject-honesty` | **FIX**（仍 not-wired 默认） |
| stub chat / mock botbot messaging | - | **PARK KEEP** |

## 改动

1. `web/lib/orafo/production-receipt-evidence-source-honesty.ts` + `.test.ts`
2. `web/lib/orafo/local-production.ts`：accept 可选 `evidenceSource`；与 objective 组合门禁
3. `web/components/local-production-workbench.tsx`：可选 `reviewEvidence`；canAccept / 状态文案
4. `web/lib/orafo/bot-accept-reject-honesty.ts`：approve 携带 `productionReceipt` 时核对
5. 本 handoff + AUDIT + TIP

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/production-receipt-evidence-source-honesty.test.ts
```

**21 passed**

（连带：artifact-objective 13 + bot-accept-reject 8 → 相关合计 42 passed）

## 约束 / PARK

- 勿 invent openInAgent / resultRef / payment / G-04 / Decision / GPU / harness fake
- 勿 xiaopai deep；勿 live messaging；stub chat PARK KEEP
- 独立 WT 自 A21-N02 TIP；未改 N02 tip
- **未启动 A22**
- 勿 push

## Tip SHA

`0012ba753c01d90dd2979226333ba3d9bc7381e0` (short `0012ba753`)

- **code tip**: `0012ba753c01d90dd2979226333ba3d9bc7381e0`
- **base**: `50fa65c81f7c37214b014f699c282f9780f4c0bc` (A21-N02)
