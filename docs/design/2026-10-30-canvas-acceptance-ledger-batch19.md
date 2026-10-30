# Canvas acceptance ledger - Batch19 (o6)

AS_OF: 2026-10-30 Asia/Singapore · inventory 非薄片 M-制作卡 / DD-* against base tip `33ddd3122` -> ledger tip `ab2217a5e`. Local only — do not push.

Scope: read-only ledger for M-制作卡 + DD-* Page IDs (and related partials). Cite tip/docs vs not implemented; classify 已有文档/规则-only / 未做 / 诚实阻断. **No business feature code changes.** Optional `--ds-*` CSS pilot: **skipped** (no `--ds-*` / design-std in `web/`; existing tokens are `--canvas-*`).

Hard avoid: poster/workbench 图文海报导出; layer-animation*; feat-b/c product rewrites; G-04/Decision/DeepSeek/harness; never push; no history rewrite.

## Tips

| SHA | Role |
| --- | --- |
| `33ddd3122` | tip at Batch19 start (Batch18 annotate) |
| `0ba0d25cd` / `69078e49c` | Batch18 ledger + annotate |
| `6244cc274` / `6a1f8d594` | feat-b CLEAR / handoff annotate (制作卡 mega not shipped) |
| `9e0afea4c` / `bbd4c8935` | Batch13: DD-宫格/拉片 honest toast; M-时间线 frame/cross-track note |
| `35c0600ac` | Batch12: DD-拉宽/小地图/三点 skip (no thin host) |
| `ab7d577c9` | Batch11: M-时间线 JL/Redo boundary; M-静帧/快捷键 |

## Sources (docs / code — read-only)

- `docs/design/ORAFO-画布与制作工具深设计.md` §1–2 制作卡/端口/五批/展开; §5.3 宫格; §6 拉片; §7/§13.10 J/L·三点·多机; §12 long-term
- `docs/design/2026-10-20-canvas-progress.md` L79: 制作卡…多机位 currently no matching impl under `web/components/canvas`
- `docs/design/feature-progress/snapshot.json` parent「制作卡、端口与五种批量」children (boundary: 还没有页面)
- `docs/design/2026-10-20-canvas-frontend-design.md` `--canvas-*` token table (not `--ds-*`)
- Code: `web/lib/orafo/canvas-module-boundaries.ts` (gridSplit / remakeEvidence notices); `web/lib/orafo/film-timeline-feedback.ts` (JL/Redo/frame/export); `web/components/canvas/film-production.tsx` `planBlocked` only; `web/components/canvas/canvas-tokens.css` + `workspace-shell.css`

## Matrix (Page IDs)

| ID | Page status kept | classify | tip/docs vs code |
|----|------------------|----------|------------------|
| M-制作卡 | **open** | **已有文档/规则-only** | Deep design + snapshot boundaries; feat-b only `planBlocked` honesty @ film-production — **not** 制作卡本体/端口/五批/展开. Do not invent mega done. |
| DD-制作卡 | **open** | **已有文档/规则-only** | Spec §1; no ProductionCard surface in `web/components/canvas` |
| DD-端口 | **open** | **已有文档/规则-only** | Spec §2 port contracts (mask/depth/pose/tail); no typed ports UI |
| DD-五批 | **open** | **已有文档/规则-only** | Spec §2 five batch kinds; ordinary qty ≠ five-batch (snapshot boundary) |
| DD-展开 | **open** | **已有文档/规则-only** | Spec §4.2 expand actual InputBundle before send; no page对照 |
| DD-结果集 | **open** | **已有文档/规则-only** | Spec ResultSet view; candidates still on content cards only |
| DD-打组 | **open** | **未做** | Spec independent group/frame; canvas has multi-select bar but no 打组 product |
| DD-成片 | **open** | **诚实阻断 (GPU/render)** | No compiled render plan → MP4/海报 file out; D6-07 export dialog gate ≠ 成片文件; engines/GPU out of thin-slice |
| DD-宫格 | **partial** KEEP | **已有文档 + 诚实 toast** | Batch13 `gridSplitNotLandedNotice`; 九宫格入口=提示词, 切格未落地 — no upgrade |
| DD-拉片 | **partial** KEEP | **已有文档 + 诚实 toast** | Batch13 `remakeEvidenceNotLandedNotice`; 逐帧/复刻入口≠拉片证据 — no upgrade |
| DD-拉宽 | **open** | **未做** | Batch12 skip: 无可承托薄片宿主 |
| DD-小地图 | **open** | **未做** | Batch12 skip: 无可承托薄片宿主 |
| DD-三点 | **open** | **未做** | Spec §13.10; Batch12 skip: 无可承托薄片宿主 |
| DD-JL | **open** | **诚实阻断 / 未做** | Batch11 `timelineJlCutUnavailableNotice`; M-时间线 stays partial — 真 J/L 未开 |
| DD-多机位 | **open** | **已有文档/规则-only** | Spec §13.10 multi-cam; no UI |
| DD-同物多板 | **open** | **未做** | Batch13 skip: 无可承托诚实 toast 宿主（不假开限制） |
| DD-服务端画板 | **open** | **未做** | Cross-browser independent server board docs — not landed |
| M-时间线 (related partial) | **partial** KEEP | untouched | Frame/cross-track/JL/Redo honesty already; 真 J/L·Redo·成片渲染仍未开 — no upgrade |

## Part B — `--ds-*` CSS pilot

**SKIP.** Search `web/` for `design-std` / `--ds-` / `design-tokens`:

- No `--ds-*` custom properties in any `.css`
- No `design-std` module
- Existing design tokens: `--canvas-*` in `canvas-tokens.css` (documented in `2026-10-20-canvas-frontend-design.md`); `workspace-shell.css` already maps chrome to `--canvas-*` / `--type-*`
- Inventing a parallel `--ds-*` namespace without admin brief would not be a reversible map-to-existing pilot — leave shell alone

## Acceptance track

All Batch19 inventory IDs are **非薄片 / 规则-only / 诚实阻断 / 无宿主未做**. No status upgrades. No product code in this commit.

### CLEAR-验收待命

o6 Batch19 canvas thin-slice path for these IDs is **CLEAR-验收待命**. Remaining Page opens are mega / GPU / no-host — not o6 residual thin work.

### Suggested next product thin-slice IDs (admin assign to others)

Canvas Page open/partial IDs above are **not** thin. Concrete open checklist IDs *outside* this mega that could still be thin product (home/skill UX from track-c backlog / non-canvas):

| Suggest ID | why thin-eligible | note |
|------------|-------------------|------|
| **C02** | home recent vs 接续 dedupe | `studio-home` recent may duplicate 接续 — small UX |
| **C03** | thumb broken-image fallback | home/灵感/技能缩略图 vs 生成历史 parity |
| **C04** | project list sort/filter | title-only search; optional sort — bounded |
| **C05** | archive collection identity | archive non-empty still generic continue copy |
| **C06** | skill library clear-all filters | empty combo lacks one-step clear |

**Not** suggest as thin (need dedicated track / engines): M-制作卡, DD-制作卡, DD-端口, DD-五批, DD-展开, DD-结果集, DD-打组, DD-成片, DD-多机位, DD-JL product, DD-服务端画板.

Hosts still missing (admin may assign honesty-toast only if a host appears): DD-拉宽, DD-小地图, DD-三点, DD-同物多板.

## Notes

- 0 downgrades of prior done; partials stay partial; opens stay open
- Did not stage dirty shared-tree / `.tmp-*` / feat-a / feat-b/c production
- Page `c57ce0ae` order **5j** + AS_OF after commit

## Commit tip

`ab2217a5e` / annotate `e8af6c1b5` — docs(design): canvas acceptance ledger batch19 — 非薄片 M/DD inventory CLEAR-验收待命

Base before this commit: `33ddd3122`. Local only — do not push.
