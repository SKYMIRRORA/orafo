# Track5 A21-N02 单类产物客观检查与补证矩阵（thin honesty）

- **时间**：2026-10-31 22:10 Asia/Singapore（UTC+8）
- **分支**：`mod5/a21-n02-artifact-objective-check`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-a21-n02-20261031\orafo`
- **base**：A20-N04 HEAD `b712dbbbb72987b2c9afa9cfe67a037c3e5cf8c2`（code tip `341fc9e75`）
- **勿 push**；勿 ping Kane；勿 CloudAgent；勿 PR
- **Outcome**：**FIX tip**（本地）
- **STOP**：未启动 A21-N05

## 语义（诚实；勿 invent）

| 概念 | 行为 |
|---|---|
| 单类产物 | 一次只评估一种 artifact type：`local.asset_inspect` 或 `local.text_prepare` |
| 补证矩阵 | asset_inspect：contract / checks / payload / refs；text_prepare：contract / checks / payload |
| `pass` | 全部 required slot satisfied；**唯一**允许 `allowAcceptance=true` |
| `fail` | contractPassed===false（violated）；≠ not_assessable |
| `not_assessable` | 关键证据为 null/undefined，或未知 recipe；≠ fail ≠ pass；**永不自动验收** |
| `needs_evidence` | 证据明确缺失（空 checks / 无 payload / 空 refs）；≠ not_assessable；**永不因缺证自动验收** |
| 优先级 | fail > not_assessable > needs_evidence > pass |

## 验收

| 项 | 位置 | Verdict |
|---|---|---|
| 客观检查 + 矩阵 | `assessArtifactObjective` | **FIX** |
| 四态区分 + never auto-pass | vitest | **FIX** |
| local accept 薄接线 | `local-production-workbench.tsx` canAccept；`local-production.ts` accept() | **FIX** |
| stub chat / mock botbot messaging | - | **PARK KEEP** |

## 改动

1. `web/lib/orafo/artifact-objective-check-honesty.ts` + `.test.ts`
2. `web/components/local-production-workbench.tsx`：canAccept 改走 `objective.allowAcceptance`；缺证/不可判断展示 status
3. `web/lib/orafo/local-production.ts`：accept() 拒绝 `!objective.allowAcceptance`
4. 本 handoff + AUDIT + TIP

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/artifact-objective-check-honesty.test.ts
```

**13 passed**

## 约束 / PARK

- 勿 invent openInAgent / resultRef / payment / G-04 / Decision / GPU / harness fake
- 勿 xiaopai deep；勿 live messaging；stub chat PARK KEEP
- 独立 WT 自 N04 HEAD；未改 N04 tip
- **未启动 A21-N05**
- 勿 push

## Tip SHA

: `fbb20fa53bab21aabadb1586fa0743dfe16d13d9` (fbb20fa53)