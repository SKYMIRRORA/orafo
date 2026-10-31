# R-1031 feat-a batch-45 — A24-N06 同名只读对象选择前消歧 INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A24-N06** only — 同名只读对象选择前消歧
**Start tip:** `2209912f09ae6ef70fec8eaaeb54b28cb8e3862e` (`2209912f0`) — batch-44 A24-N01 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~22:55+08
**No push. No PR.**

## Goal
Before selecting a same-named read-only object, require disambiguation. Do **not** silently pick one of several identically named read-only targets. Extend prior soleSelect honesty (count===1 by id) with name-collision awareness for read-only pickers (assets / CIP / catalogs / reuse).

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| soleSelectDefaultId | `sole-select-default.ts` + A1/A2/A3 wires (asset-reuse / creative-source / CIP) | **KEEP** — never invents among many ids; sole id auto-advance OK; does **not** see display-name collisions |
| Asset reuse target | `asset-reuse.tsx` / `assetReuseDefaultTargetId` | soleSelect KEEP; option label is bare `project.name` → same-titled targets look identical (**GAP** label) |
| CIP library / target entity / project | `character-identity-panel.tsx` | soleSelect A3 KEEP; library `item.name · N 个版本`, entity `entity.title`, project `project.title` — bare names when duplicates (**GAP** label) |
| Creative source / media | `creative-tools.tsx` / `creative-media-source.tsx` | soleSelect KEEP; asset options already append id via `formatCreativeAssetOptionLabel` (**KEEP**); project options use title only (**soft** label) |
| Project asset library | `project-asset-library.tsx` | **GAP** — `onSelectProject(projects[0].id)` among many (batch-16 noted more aggressive than sole-rule). Silent first pick is dishonest when that project's title collides with another |
| Asset library upload target | `asset-library.tsx` | sole when `projects.length===1` only — **KEEP** |
| Xiaopai open-by-title | `xiaopai-protocol.ts` | **KEEP** exemplar — multiple same title → issue, no silent open |
| Novel / film same-name | canvas novel-prop / film continuity | **PARK** — canvas / o6 forbidden adjacency |
| method-reuse sole version | A4 prior park | **PARK** — UI forbids auto-latest |
| Model catalog `pickModel` → `list[0]` | `model-catalog.ts` | **PARK** — modality fallback not a named read-only object picker; out of this knife |
| page.tsx `projects[0]` library/skill defaults | `web/app/page.tsx` | **PARK** soft — host defaults adjacent; not this picker knife |
| Download expansion | prior | **PARK KEEP** |
| listProjectRows `??[]` / script-assistant cancel-on-abort | A23 soft parks | **PARK** stay |

## Gap (actionable honesty thin slice)
No shared helper classifies **name-unique vs name-ambiguous** before a read-only silent select, or forces option-label disambiguation when display names collide. soleSelect only sees id cardinality. Sharpest silent-pick risk in Track A pickers: project-asset-library first-of-many when the first title is shared. CIP / asset-reuse selects show colliding names without id suffix (unlike creative asset labels).

## Slice
1. Pure helper `web/lib/orafo/same-name-read-select.ts` — classify / resolve-unique-by-name / block silent pick on name collision / option label with id when ambiguous.
2. Wire `project-asset-library.tsx` silent default through helper (`preferFirstIfUniqueName`) so same-titled first row is **not** auto-selected.
3. Wire CIP library + target-entity + target-project option labels and asset-reuse project labels through `sameNameReadOptionLabel`.
4. Vitest: helper unit cases + soleSelect KEEP note.

## Out of scope / parked
- Download poster / conversation / workbench expansion — PARK KEEP
- method-reuse A4 / review checkboxes A5 — PARK
- Canvas novel/film same-name — forbidden / PARK
- page.tsx host `projects[0]` defaults — soft PARK
- model-catalog list[0] modality fallback — PARK
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A25-N01, A25-N05, A26-N02, or A26-N04
