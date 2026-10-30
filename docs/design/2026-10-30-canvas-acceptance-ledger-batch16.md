# Canvas acceptance ledger — Batch16 (o6)

AS_OF: 2026-10-30 Asia/Singapore · reconcile Batches 8–13 done items against shared tip (post Batch15 `8eb4bf298`; worktree tip base 252d55779 before this commit). Local only — do not push.

Scope: Batches 8–13 already-done / partial items (D5-01..04, B-06/B-07, D6-06..10, M-静帧/快捷键/故事板/首页/控件/智能体/平台, DD-宫格/拉片, M-时间线 partial). No feature work; no status upgrades for partials.

Hard avoid: poster/workbench export paths; feat-b (D5-05..09 / 制作卡·端口·五批); feat-c (D6-01..05 / layer-animation*); never push.

## Vitest (cohort)

```
cd web
npx vitest run --passWithNoTests \
  lib/orafo/entity-revisions.test.ts \
  lib/orafo/story-state.test.ts \
  lib/orafo/drama-project-memory.test.ts \
  lib/orafo/project-list-state.test.ts \
  lib/orafo/film-timeline-feedback.test.ts \
  lib/orafo/still-frame-feedback.test.ts \
  lib/orafo/canvas-shortcuts.test.ts \
  lib/orafo/canvas-module-boundaries.test.ts \
  lib/orafo/canvas-batch16-evidence.test.ts
# -> 9 files / 77 tests PASS
```

Thin source-scan: `web/lib/orafo/canvas-batch16-evidence.test.ts`.

## Matrix

| ID | batch | status kept | evidence |
|----|-------|-------------|----------|
| D5-01 | 8 | done GREEN | vitest entity-revisions + batch16-evidence askInvalidate/失联文案 |
| D5-02 | 8 | done GREEN | batch16-evidence 本机预览章界 vs 章界已写入工程 |
| D5-03 | 9 | done GREEN | vitest story-state + batch16-evidence rebindStoryStateAnchors |
| D5-04 | 9 | done GREEN | vitest drama-project-memory + batch16-evidence aria-describedby |
| B-06 | 9 | done GREEN-code | batch16-evidence CommunityRecommendations in page.tsx |
| B-07 | 9 | done GREEN | vitest project-list-state + batch16-evidence store wiring |
| D6-06 | 10 | done GREEN | vitest film-timeline-feedback + batch16-evidence wire |
| D6-07 | 10 | done GREEN | same + film-export-open-blocked |
| D6-08 | 10 | done GREEN | same + 下载字幕 / readOnly=navigationOnly |
| D6-09 | 10 | done GREEN | same + trackLockExplanation |
| D6-10 | 10 | done GREEN | same + timelineNoopSaveNotice |
| M-静帧 | 11 | done GREEN | vitest still-frame-feedback + batch16-evidence |
| M-快捷键 | 11 | done GREEN | vitest canvas-shortcuts |
| M-时间线 | 11/13 | **partial** KEEP | 帧准/跨轨/JL·Redo 边界已挂；真 J/L·Redo/成片未开 — 勿升档 |
| M-故事板 | 12 | done GREEN | vitest canvas-module-boundaries |
| M-首页 | 12 | done GREEN | same |
| M-控件 | 12 | done GREEN | same |
| M-智能体 | 12 | done GREEN | same |
| M-平台 | 13 | done GREEN | same generalCreationPlatformBoundaryNote |
| DD-宫格 | 13 | **partial** KEEP | gridSplitNotLandedNotice — 勿升档 |
| DD-拉片 | 13 | **partial** KEEP | remakeEvidenceNotLandedNotice — 勿升档 |

## Notes

- 0 downgrades; partials stay partial.
- Did not stage dirty shared-tree files unrelated to this ledger.
- Page `c57ce0ae` order **5g** + AS_OF after commit.

## Commit tip

43e7fd6d2 — docs(canvas): Batch16 acceptance reconcile ledger (Batches 8-13 done)

Base before this commit: 252d55779. Local only — do not push.