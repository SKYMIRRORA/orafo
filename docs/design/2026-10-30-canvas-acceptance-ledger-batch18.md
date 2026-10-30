# Canvas acceptance ledger — Batch18 (o6)

AS_OF: 2026-10-30 Asia/Singapore · reconcile feat-b closeout tips `6244cc274` / prior `6a1f8d594` (product `9460af5d0`; D5 wire `6347a3ed5` + openapi `04804e49b`). Local only — do not push.

Scope: D5-05～09 (canvas titles), M-制作卡 / DD-* (制作卡/端口/五批 etc.), and partials feat-b claimed. Read-only evidence; no feat-b business rewrites; no o6 feature / layer-animation* / poster-export edits.

Hard avoid: rewrite feat-b production; invent done for 制作卡 mega; push; ask Kane.

## Tips

| SHA | Role |
| --- | --- |
| `6244cc274` | feat-b CLEAR annotate (novel/script honesty CLEAR; shipped none) |
| `6a1f8d594` | feat-b accept-handoff tip SHA fix |
| `9460af5d0` | feat-b product: R-1021-12 emotion surface + accept note (ID remap ≠ canvas) |
| `04804e49b` | Track B: D5-05 openapi `hasMore`/`nextCursor`/`after` |
| `6347a3ed5` | D5-05～09 canvas-title wires (knowledge continue / 4000 maxLength / keep≠close intent / beat·reveal limits / chapter search+page) |
| `ae9c98fe9` / `2510ff69e` | Batch17 tip + annotate (feat-c; not restaged) |

ID note: feat-b accept handoff remaps D5-05～09 to film-production / empty-list stories that **do not match** this Page's canvas titles. **This ledger follows canvas titles** (same rule as Batch17 vs feat-c).

## Vitest (cohort)

```
cd web
npx vitest run --passWithNoTests \
  lib/orafo/knowledge-source-pages.test.ts \
  lib/orafo/novel-chapter-list.test.ts \
  lib/orafo/emotion-surface-state.test.ts \
  lib/orafo/canvas-batch18-evidence.test.ts
# -> expect: knowledge-source-pages 3 + novel-chapter-list 2 + emotion-surface-state 6 + batch18 evidence 8 PASS
```

Thin source-scan: `web/lib/orafo/canvas-batch18-evidence.test.ts` (scans existing symbols only).

## Matrix (canvas titles)

| ID | title | classify | evidence |
|----|-------|----------|----------|
| D5-05 | 知识搜索截断无下一页 | **已对账 GREEN** | `mergeKnowledgeSourcePages` / `knowledgeSourcesContinueAvailable` + UI «加载更多知识来源» when `hasMore`+`nextCursor` @ `drama-project-knowledge.tsx`; openapi `after`/`hasMore`/`nextCursor` @ `04804e49b`; helpers @ `6347a3ed5` |
| D5-06 | 比较候选无 4000 字上限 | **已对账 GREEN** | `EMOTION_COMPARISON_LIMIT = 4000` + textarea `maxLength` + status «已到上限» + compare disabled over limit @ `emotion-comparison.tsx` (`6347a3ed5`) |
| D5-07 | 保留候选直接关创作意图 | **已对账 GREEN** | `onReturn={() => setComparisonOpen(false)}` (was `props.onClose`) — «保留候选并返回剧本» closes comparison only, not 创作意图 @ `6347a3ed5` |
| D5-08 | 节拍/信息揭示上限无说明 | **已对账 GREEN** | legend/help «最多 64 / 32» + `id="emotion-beat-limit"` / `emotion-reveal-limit` + `aria-describedby` when at cap @ `emotion-workspace.tsx` (`6347a3ed5`) |
| D5-09 | 章节目录无分页/搜索 | **已对账 GREEN** | `filterNovelChapters` / `pageNovelChapters` + «定位章节» search + «上一页/下一页» @ `novel-workspace.tsx` (`6347a3ed5`) |
| M-制作卡 | 制作卡、端口与五种批量 · 只定规则 | **仍属非薄片/他轨** | feat-b claimed only `planBlocked` gate honesty (film-production) — **not** 制作卡本体/端口类型/五种批处理/提交前展开. Keep Page **open**. Do not invent mega done. |
| DD-制作卡 | 制作卡本体 | **仍属非薄片/他轨** | no card/port type surface landed |
| DD-端口 | 有类型的端口 | **仍属非薄片/他轨** | rules-only |
| DD-五批 | 五种批处理 | **仍属非薄片/他轨** | rules-only |
| DD-展开 | 提交前展开实际发送的输入 | **仍属非薄片/他轨** | not landed |
| DD-结果集 / DD-打组 | 结果集合 / 打组 | **仍属非薄片/他轨** | not in feat-b ship set |
| DD-成片 / GPU / 大渲染 | 成片/渲染 | **诚实阻断** | engines / GPU out of feat-b; do not fake Fixed |
| M-时间线 / DD-宫格 / DD-拉片 | (prior partials) | untouched | Batch16/17 already partial; feat-b did not claim upgrade |

Bonus (not canvas D5 IDs): R-1021-12 emotion surface @ `9460af5d0` shipped; feat-b CLEAR tip `6244cc274` shipped **none** new slices.

## Blockers (explicit; do not fake)

1. **制作卡 mega** (M-制作卡 / DD-制作卡·端口·五批·展开) — rules-only; planBlocked ≠ product 制作卡.
2. **GPU / 成片 / 大渲染** — honest block; not feat-b thin-slice.
3. Out of Batch18: feat-c already Batch17; poster/workbench export; feat-a dirty tree.

## Acceptance track

feat-b closeout tips have **canvas-title D5-05～09** to mark done (evidence above). After Page update, feat-b acceptance scope is **CLEAR 待命** — remaining Page opens are non-thin / other-track / GPU, not feat-b residual thin slices. Do not invent 制作卡 mega done.

## Notes

- 0 downgrades of prior done items.
- Did not stage dirty shared-tree / feat-a / .tmp-* scratch.
- Page `c57ce0ae` order **5i** + AS_OF after commit.

## Commit tip

`0ba0d25cd` — docs(design): canvas acceptance ledger batch18 — feat-b D5-05～09 GREEN, 制作卡 mega stays open

Base before this commit: `2510ff69e`. Annotate of this tip SHA follows. Local only — do not push.
